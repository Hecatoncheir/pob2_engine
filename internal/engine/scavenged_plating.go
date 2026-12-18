package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	platingAction = "ScavengedPlatingPlayer"
	revelryAction = "SanguineRevelryPlayer"
)

type platingState struct {
	ends           []float64
	limit, gain    int
	duration, more float64
	record         *barbSequence
	hit            *thornHit
	target         native.Target
}

func salvageBuff(m build.Model, r *calculation.Result, id string, val func(string) float64, duration float64, source string) {
	s := r.Stats
	if len(m.Groups) == 1 {
		missing(r, source+".source", "Добавьте активную атаку для проверки эффекта в ротации.")
	}
	if id == revelryAction {
		s["FuriousRage"] = val("sanguine_revelry_rage_gain_per_pickup")
		s["FuriousInterval"] = val("create_furious_remnant_when_hitting_bleeding_enemies_once_every_x_ms") / 1000
		s["FuriousKillPct"] = val("sanguine_revelry_%_change_to_create_remnant_on_killing_bleeding_enemy")
		s["FuriousLifetime"] = val("base_remnant_duration_ms") / 1000
		s["FuriousLifePct"] = val("sanguine_revelry_remnant_restore_%_permyriad_of_max_life_per_5_current_rage") / 10000
		r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
		assumption(r, source, "Багровый пир проверяет кровотечение перед попаданием. Подбор сначала даёт ярость, затем восстанавливает здоровье за каждые пять единиц текущей ярости.")
		return
	}
	s["PlatingLimit"] = val("scavenged_plating_maximum_stacks_display")
	s["PlatingArmourPct"] = val("scavenged_plating_armour_+%_final_per_stack")
	s["PlatingDuration"] = duration
	s["PlatingThorns"] = (val("scavenged_plating_thorns_minimum_physical_damage") + val("scavenged_plating_thorns_maximum_physical_damage")) / 2
	s["PlatingGain"] = []float64{1, 2, 5, 10}[enemyRank(m)]
	assumption(r, source, "Переработанная броня даёт отдельные заряды при полном разрушении брони одной цели. Урон шипов учитывается для входящих попаданий ближнего боя.")
}

func (p *rotationPlan) prepareSalvage(m build.Model, r *calculation.Result, target native.Target) {
	f, s := p.fight, r.Stats
	f.setupFinishing(m, r, p.manual)
	if s["FuriousRage"] > 0 {
		f.setupRevelry(m, r)
	}
	if s["PlatingLimit"] <= 0 {
		return
	}
	v := &f.gems.standards.plate
	v.limit, v.gain = int(s["PlatingLimit"]), int(s["PlatingGain"])
	v.more, v.duration = s["PlatingArmourPct"], s["PlatingDuration"]
	if f.armour == nil {
		missing(r, "plating", "Для получения зарядов нужен источник полного разрушения брони.")
	}
	if m.Config["incomingMelee"].Value != "true" || f.defence == nil || len(p.manual) == 0 {
		return
	}
	g := p.manual[0]
	v.record = &barbSequence{name: "Plating"}
	g.barbs = append(g.barbs, v.record)
	v.target = target
	mods := slices.Clone(r.Modifiers)
	mods = slices.DeleteFunc(mods, func(m modifier.Modifier) bool { return m.Stat == "ThornsBase.physical" || m.Stat == "BodyArmourThorns" })
	mods.Add("ThornsBase.physical", modifier.Base, s["PlatingThorns"], "plating")
	v.hit = clientScenario{s: s, mods: mods}.thornDamage()
}

func (v *platingState) armourPct(now float64) float64 {
	for len(v.ends) > 0 && v.ends[0] <= now+timeEpsilon {
		v.ends = v.ends[1:]
	}
	return float64(len(v.ends)) * v.more
}

func (f *fight) scavengePlating() {
	v := &f.gems.standards.plate
	if v.limit == 0 {
		return
	}
	v.armourPct(f.now)
	for range min(v.gain, v.limit) {
		if len(v.ends) == v.limit {
			v.ends = v.ends[1:]
		}
		v.ends = append(v.ends, f.now+v.duration)
	}
	s := f.gems.stats
	s["PeakPlatingStacks"] = math.Max(s["PeakPlatingStacks"], float64(len(v.ends)))
	s["PlatingBreaks"]++
}

func (f *fight) returnThorns() {
	v := &f.gems.standards.plate
	if v.record == nil || len(v.ends) == 0 {
		return
	}
	hit := *v.hit
	hit.stats = map[string]float64{"PhysicalAverage": v.hit.stats["PhysicalAverage"] * float64(len(v.ends))}
	target := v.target
	if f.armour != nil && f.armour.broken {
		target.Armour = 0
	}
	parts := hit.parts(target)
	v.record.damage.AddScaled(parts, 1)
	v.record.hits++
	f.gems.add("PlatingDamage", parts.Total())
}
