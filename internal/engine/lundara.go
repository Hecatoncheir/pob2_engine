package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"slices"
)

type stormGale struct {
	hit                                         *childAttack
	period, duration, interval, spread, contact float64
	projectiles, overlap, limit                 int
	storms                                      []*galeStorm
}

type galeStorm struct {
	gale *stormGale
	end  float64
}

func (g *damageGroup) prepareGale(m build.Model, r *calculation.Result, source string, support, spell clientmeta.Action, level int) {
	active := clientmeta.Actions(g.id)
	if len(active) != 1 || len(active[0].Root.Parts) == 0 {
		warn(r, source, "Не определена область бури для Порыва Лундары.")
		return
	}
	p := active[0].Root.Parts[0]
	v := &stormGale{duration: sequenceDuration(g, p, level)}
	v.limit = int(max(p.Value(level, "icestorm_max_number_of_storms"), p.Value(level, "firestorm_max_number_of_storms"), p.Value(level, "batstorm_maximum_number_of_storms_allowed"), p.Value(level, "number_of_tornados_allowed")))
	rate := effectRecovery(g.damage.Mods, support, 0, nil)
	if v.duration <= 0 || rate <= 0 {
		warn(r, source, "Для Порыва Лундары требуется конечная длительность бури и положительная скорость восстановления.")
		return
	}
	v.period = support.Parts[0].Value(1, "support_lundaras_gale_base_repeat_interval_ms") / 1000 / rate
	if !v.prepareTwisters(m, g, spell, level) {
		warn(r, source, "Для смерча Лундары нет данных на выбранном уровне.")
		return
	}
	g.gale = v
	g.children = append(g.children, v.hit)
	assumption(r, source, "Каждая буря выпускает смерчи после полного интервала. Вытеснение бури прекращает новые волны. Время выпуска снарядов распределено равномерно, по умолчанию цель пересекает один смерч от волны.")
}

func (v *stormGale) prepareTwisters(m build.Model, g *damageGroup, spell clientmeta.Action, level int) bool {
	p := spell.Parts[0]
	v.interval = p.Value(level, "twister_hit_interval_ms") / 1000
	v.projectiles = int(p.Value(level, "base_number_of_projectiles"))
	v.spread = p.Value(level, "twister_projectiles_nova_randomly_over_x_ms") / 1000
	v.overlap = min(v.projectiles, int(configured(m, "grantedProjectilesOnTarget", 1)))
	length := effectSeconds(g.damage.Mods, p.Value(level, effectTime))
	v.contact = min(length, configured(m, "twisterContact", length))
	base := (p.Value(level, "spell_minimum_base_physical_damage") + p.Value(level, "spell_maximum_base_physical_damage")) / 2
	if v.period < .001 || v.interval <= 0 || v.projectiles <= 0 || base <= 0 {
		return false
	}
	hit := &damageGroup{id: spell.ID, index: g.index, automatic: true}
	hit.damage = triggeredDamage(g.damage, p, level, base, "Physical", "spell")
	if kind := int(configured(m, "galeGround", 0)); kind > 0 && kind <= 3 {
		element := []string{"", "Cold", "Fire", "Lightning"}[kind]
		bonus := base * p.Value(level, "twister_gain_%_elemental_damage_of_corresponding_type") / 100
		extra := triggeredDamage(g.damage, p, level, bonus, element, "spell").Stats["AverageDamage"]
		hit.damage.Stats[element+"Average"] = extra
		hit.damage.Stats["AverageDamage"] += extra
		hit.damage.Stats["HitDPS"] += extra
	}
	v.hit = &childAttack{hit: hit, event: onGale}
	return true
}

func (v *stormGale) start(f *fight) {
	v.storms = slices.DeleteFunc(v.storms, func(s *galeStorm) bool { return s.end <= f.now+timeEpsilon })
	if v.limit > 0 && len(v.storms) >= v.limit {
		v.storms[0].end = f.now
		v.storms = v.storms[1:]
	}
	s := &galeStorm{gale: v, end: f.now + v.duration}
	v.storms = append(v.storms, s)
	s.schedule(f)
}

func (s *galeStorm) schedule(f *fight) {
	at := f.now + s.gale.period
	if at < s.end-timeEpsilon && at <= f.seconds+timeEpsilon {
		f.queueAttack(scheduledAttack{at: at, event: s.release})
	}
}

func (s *galeStorm) release(f *fight) {
	if s.end <= f.now+timeEpsilon {
		return
	}
	v := s.gale
	v.hit.casts++
	f.gems.add("LundaraTwisters", float64(v.projectiles))
	s.schedule(f)
	for i := range v.overlap {
		delay := v.spread * (float64(i) + .5) / float64(v.overlap)
		v.twister(f, f.now+delay)
	}
}

// После запуска смерч живёт независимо от породившей его бури.
func (v *stormGale) twister(f *fight, start float64) {
	end := start + v.contact
	for at := start; at < end-timeEpsilon && at <= f.seconds+timeEpsilon; at += v.interval {
		f.queueAttack(scheduledAttack{at: at, hit: v.hit.hit, factor: 1})
	}
}
