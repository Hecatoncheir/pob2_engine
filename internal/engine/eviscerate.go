package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const eviscerateID = "Metadata/Items/Gems/SkillGemEviscerate"

func eviscerateStats(r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	const key = "eviscerate_number_of_flickers_per_frenzy_charges_consumed"
	r.Stats["EviscerateChargesRequired"] = p.Value(g.Level, "active_skill_requires_X_frenzy_charges")
	r.Stats["EviscerateFlickersPerFrenzy"] = math.Floor(p.Value(g.Level, key) + a.QualityBonus(g.Quality, key))
	r.Stats["EviscerateSpeedMorePct"] = p.Value(g.Level, "eviscerate_attack_speed_+%_final_while_flickering")
	r.Stats["EviscerateMorePerStrikePct"] = p.Value(g.Level, "skill_kill_zone_damage_+%_final_per_flicker")
	r.Stats["EviscerateBaseZoneMetres"] = p.Value(g.Level, "eviscerate_base_zone_radius") / 10
	r.Stats["EviscerateZoneGrowthPerKillPct"] = p.Value(g.Level, "eviscerate_radius_+%_per_kill")
	r.Stats["EviscerateZoneGrowthLimitPct"] = p.Value(g.Level, "eviscerate_radius_+%_per_kill_maximum")
	assumption(r, source, "Первая цель находится в зоне серии. Каждый следующий удар получает прибавку за предыдущие удары. Приобретение зарядов ярости на время серии приостановлено.")
}

func (f *fight) readyForEviscerate(g *damageGroup) bool {
	return (g.packFlicker == nil || g.packFlicker.targets > 0) && g.bonus("NoChargeSpend") == 0 && f.charges.pools[frenzy].current >= g.damage.Stats["EviscerateChargesRequired"]
}

func (f *fight) nextEviscerateCharge(g *damageGroup) float64 {
	if (g.packFlicker != nil && g.packFlicker.targets == 0) || g.bonus("NoChargeSpend") > 0 {
		return f.seconds
	}
	p := &f.charges.pools[frenzy]
	next := nextCharge(p.incoming, p.gainRate)
	if p.deflectPeriod > 0 {
		next = min(next, p.nextDeflect)
	}
	return min(f.seconds, max(g.ready, next))
}

// Параметры группы задаются один раз на бой. Остаток здоровья переживает
// перерыв между сериями, радиус и награды за убийства относятся к одной серии.
type flickerPack struct {
	life, remaining, distance, radius, base, growth, limit float64
	targets, bonus, kills, extra                           int
}

func (g *damageGroup) prepareFlickerPack(m build.Model, r *calculation.Result) {
	s := g.damage.Stats
	pool := r.Stats["EnemyHitPool"]
	others := int(configured(m, "nearbyEnemies", 0))
	if pool <= 0 {
		if others > 0 {
			missing(r, "enemyFinalLife", "Для перехода между целями «Потрошения» укажите здоровье противника. Без него рассчитан бой с одной выживающей целью.")
		}
		return
	}
	name := "normal"
	switch opponentKind(m.Config["enemyProfile"].Value) {
	case "magic":
		name = "magic"
	case "rare", "unique", "mapBoss", "pinnacle":
		name = "rare_and_unique"
	}
	p := clientmeta.Actions(g.id)[0].Root.Parts[0]
	radius := s["EviscerateBaseZoneMetres"]
	g.packFlicker = &flickerPack{life: pool, remaining: pool, targets: 1 + others,
		distance: configured(m, "flickerTargetDistance", 0), radius: radius, base: radius,
		growth: s["EviscerateZoneGrowthPerKillPct"], limit: s["EviscerateZoneGrowthLimitPct"],
		bonus: int(p.Value(1, "eviscerate_additional_flickers_from_"+name+"_kills"))}
	assumption(r, "rotation.eviscerate", "Цели имеют одинаковые здоровье, щит и редкость. Считаются средние попадания самой серии, без постороннего урона. Следующая цель доступна на заданном расстоянии от центра.")
}

func (v *flickerPack) hit(damage float64, s map[string]float64) {
	v.remaining -= damage
	if v.remaining > 0 || v.targets == 0 {
		return
	}
	v.targets--
	v.kills++
	v.radius = v.base * (1 + min(v.limit, v.growth*float64(v.kills))/100)
	s["EviscerateKills"]++
	s["EvisceratePeakRadiusMetres"] = max(s["EvisceratePeakRadiusMetres"], v.radius)
	v.remaining = v.life
	if v.targets == 0 || v.distance > v.radius+timeEpsilon {
		v.targets = 0
		return
	}
	v.extra += v.bonus
	s["EviscerateExtraStrikes"] += float64(v.bonus)
}

func (v *flickerPack) extend(plan *strikePlan) bool {
	if v == nil {
		return true
	}
	plan.repeats += v.extra
	v.extra = 0
	return v.targets > 0
}
