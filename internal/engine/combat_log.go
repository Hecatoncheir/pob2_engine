package engine

import (
	"cmp"
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const eventDisplayLimit = 2048

func (f *fight) record(g *damageGroup, kind string, weight, damage float64) *calculation.CombatEvent {
	if f.skipLog || g == nil {
		return nil
	}
	log := &f.log
	if len(log.Events) >= eventDisplayLimit {
		log.Omitted++
		return nil
	}
	e := calculation.CombatEvent{At: f.now, Group: g.index, Kind: kind, Skill: g.id, Mana: f.mana.current, Life: min(f.life.cap+1, f.life.current+1), Weight: weight, Damage: damage}
	if f.logShield != nil {
		shield := *f.logShield
		e.Shield = &shield
	}
	for i, p := range f.charges.pools {
		e.Charges[i] = p.current
	}
	if weight > 0 {
		e.Duration = max(0, g.damage.Stats["Duration"])
	}
	log.Events = append(log.Events, e)
	return &log.Events[len(log.Events)-1]
}
func (f *fight) recordStrike(g *damageGroup, factor float64) {
	kind := "hit"
	if g.automatic {
		kind = "trigger"
	}
	f.record(g, kind, factor, 0)
}

func compareCombatKey(a, b combatKey) int {
	return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.skill, b.skill))
}

type combatShare struct{ weight, direct, ongoing float64 }

func (f *fight) finishLog(r *calculation.Result, trial bool, profiles map[combatKey]damageProfile) {
	if f.seconds <= 0 || len(f.log.Events) == 0 {
		return
	}
	log := &f.log
	log.Trial = trial
	log.Seconds = f.seconds
	if log.Omitted > 0 {
		diagnostic(r, "info", "events.limit", "Достигнут предел отображения событий. Полный расчёт сохранён, график для неполного журнала отключён.")
		r.CombatLog = log
		return
	}
	log.Bins = make([]float64, int(math.Ceil(f.seconds)))
	log.DamageByType = make([]map[string]float64, len(log.Bins))
	for i := range log.Bins {
		log.DamageByType[i] = make(map[string]float64)
	}
	if trial {
		diagnostic(r, "info", "events.trial", "Журнал показывает один воспроизводимый бой. Итоговый DPS усреднён по серии боёв.")
	} else {
		distributeDamage(log, r.Stats, profiles)
		assumption(r, "events.chart", "График распределяет средний урон каждого действия между событиями по их весу. Постепенный урон распределён по активным интервалам, при неизвестной длительности — от первого срабатывания до конца боя. Расход ресурсов фиксируется в момент действия.")
	}
	for _, e := range log.Events {
		parts := profiles[combatKey{e.Group, e.Skill}].direct
		for element, amount := range e.TrialDamage {
			parts.Add(element, amount)
		}
		addBin(log, binAt(log, e.At), e.Damage, parts)
	}
	r.CombatLog = log
	estimateDefeat(log, r.Stats)
}

func binAt(log *calculation.CombatLog, at float64) int {
	return min(len(log.Bins)-1, max(0, int(math.Ceil(at))-1))
}

// Урон группы уже учитывает броню, состояния и взаимоисключающие эффекты.
// Сумму из расчёта не прибавляем повторно к итоговым показателям.
func distributeDamage(log *calculation.CombatLog, s map[string]float64, profiles map[combatKey]damageProfile) {
	shares := map[combatKey]combatShare{}
	for _, e := range log.Events {
		key := combatKey{e.Group, e.Skill}
		part := shares[key]
		part.weight += e.Weight
		shares[key] = part
	}
	remaining := s["FullDPS"] * log.Seconds
	for _, id := range slices.SortedFunc(maps.Keys(shares), compareCombatKey) {
		part := shares[id]
		profile := profiles[id]
		total := profile.totalDPS * log.Seconds
		part.direct = min(total, profile.impactDPS*log.Seconds)
		if part.weight <= 0 {
			part.direct = 0
		}
		part.ongoing = total - part.direct
		shares[id] = part
		remaining -= total
	}
	for i := range log.Events {
		e := &log.Events[i]
		key := combatKey{e.Group, e.Skill}
		part := shares[key]
		if e.Weight > 0 {
			e.Damage = part.direct * e.Weight / part.weight
		}
		if part.ongoing > 0 && (e.Weight > 0 || part.weight == 0) {
			profile := profiles[key]
			if part.weight == 0 {
				profile.ongoing.AddScaled(profile.direct, 1)
			}
			spreadEffect(log, e, part.ongoing, profile.ongoing)
			part.ongoing = 0
			shares[key] = part
		}
	}
	if remaining > 1e-8 {
		var rest native.HitParts
		rest.Add("Physical", s["WindBladeDPS"])
		for _, id := range slices.SortedFunc(maps.Keys(profiles), compareCombatKey) {
			if _, found := shares[id]; !found {
				rest.AddScaled(profiles[id].direct, 1)
				rest.AddScaled(profiles[id].ongoing, 1)
			}
		}
		spread(log, 0, remaining, rest)
	}
}

// Повторное наложение продлевает покрытие. Пересечение учитывается один раз.
func spreadEffect(log *calculation.CombatLog, first *calculation.CombatEvent, damage float64, parts native.HitParts) {
	if first.Duration <= 0 {
		spread(log, first.At, damage, parts)
		return
	}
	covered := make([]float64, len(log.Bins))
	end, total := 0., 0.
	for _, e := range log.Events {
		if e.Group != first.Group || e.Skill != first.Skill || e.Duration <= 0 {
			continue
		}
		start := max(e.At, end)
		end = min(log.Seconds, max(end, e.At+e.Duration))
		for i := int(start); float64(i) < end; i++ {
			width := min(float64(i+1), end) - max(float64(i), start)
			covered[i] += width
			total += width
		}
	}
	if total == 0 {
		spread(log, first.At, damage, parts)
		return
	}
	for i, t := range covered {
		addBin(log, i, damage*t/total, parts)
	}
}
func spread(log *calculation.CombatLog, start, damage float64, parts native.HitParts) {
	if start >= log.Seconds {
		addBin(log, len(log.Bins)-1, damage, parts)
		return
	}
	for i := int(start); i < len(log.Bins); i++ {
		width := min(float64(i+1), log.Seconds) - max(float64(i), start)
		addBin(log, i, damage*width/(log.Seconds-start), parts)
	}
}
func estimateDefeat(log *calculation.CombatLog, s map[string]float64) {
	pool := s["EnemyHitPool"]
	if pool <= 0 || log.Trial {
		return
	}
	for i, v := range log.Bins {
		pool -= v
		if pool <= 0 {
			s["TimelineKillSeconds"] = min(log.Seconds, float64(i+1))
			return
		}
	}
}
