package engine

import (
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	batwingBrumeAction = "BatwingBrumePlayer"
	batwingDaggerBase  = "Metadata/Items/Weapons/OneHandWeapons/Daggers/FourDaggerUnique1"
)

type batStorm struct{ end float64 }

type batStormSeries struct {
	live    []*batStorm
	contact float64
	limit   int
}

func batwingStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	p := clientmeta.Actions(g.ID)[0].Root.Parts[0]
	s := r.Stats
	s["BatStormHitInterval"] = p.Value(g.Level, "batwing_brume_batstorm_hit_interval_ms") / 1000
	s["BatStormTravelMetres"] = p.Value(g.Level, "active_skill_base_travel_distance") / 10
	s["BatStormLimit"] = p.Value(g.Level, "batstorm_maximum_number_of_storms_allowed")
	s["BatStormEvasionMorePct"] = p.Value(g.Level, "evasion_+%_final_granted_while_within_batwing_brume_bat_swarm")
	r.Modifiers.Add("AreaHit", modifier.Base, 1, source)
	if p.Has("cannot_impale") {
		r.Modifiers.Add("CannotImpale", modifier.Base, 1, source)
	}
	if m.Config["inStealth"].Value == "true" {
		r.Modifiers.Add("SkillDuration", modifier.More, p.Value(g.Level, "from_stealth_batswarm_duration_+%_final"), source)
	}
	if m.Config["inBatwingStorm"].Value == "true" {
		r.Modifiers.Add("Evasion", modifier.More, s["BatStormEvasionMorePct"], source)
	}
}

func (g *damageGroup) prepareBatwing(m build.Model, r *calculation.Result, a *attackSeries) {
	s := g.damage.Stats
	limit := max(1, int(s["BatStormLimit"]+g.bonus("ExtraStorms")))
	s["BatStormLimit"] = float64(limit)
	a.bats = batStormSeries{limit: limit, contact: max(0, configured(m, "batwingContact", s["SkillEffectSeconds"]))}
	g.series = a
	g.damage.Target.HitsPerUse = 1
	assumption(r, "attack.batwing", "Буря возникает после применения и впервые наносит урон через один интервал. Цель остаётся в ней заданное время. Без ввода берётся полная длительность. При достижении предела удаляется старейшая буря.")
	warn(r, "attack.batwing", "Точная фаза первого попадания, геометрия после перемещения и изменение уклонения при выходе из бури не проверены в игре.")
}

func (f *fight) spawnBatStorm(g *damageGroup, factor float64) {
	a := &g.series.bats
	s := g.damage.Stats
	duration, interval := s["SkillEffectSeconds"], s["BatStormHitInterval"]
	if duration <= 0 || interval <= 0 {
		return
	}
	a.live = slices.DeleteFunc(a.live, func(v *batStorm) bool { return v.end <= f.now+timeEpsilon })
	if len(a.live) >= a.limit {
		a.live[0].end = f.now - 2*timeEpsilon
		a.live = a.live[1:]
	}
	storm := &batStorm{end: f.now + duration}
	a.live = append(a.live, storm)
	until := min(storm.end, f.now+a.contact, f.seconds)
	for at := f.now + interval; at <= until+timeEpsilon; at += interval {
		f.queueAttack(scheduledAttack{hit: g, at: at, factor: factor, batStorm: storm})
	}
}
