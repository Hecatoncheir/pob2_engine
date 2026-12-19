package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const bearFuryAction = "BearFuryOfTheMountainPlayer"

func bearFuryStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	channelStats(m, r, g, a)
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["ChannelBaseManaPerMinute"] = a.Timing(g.Level).Cost["ManaPerMinute"]
	s["FuryOfTheMountainFissureLimit"] = p.Value(g.Level, "fury_of_the_mountain_base_maximum_number_of_fissures")
	s["FuryOfTheMountainFissureSeconds"] = p.Value(g.Level, "base_skill_effect_duration") / 1000
	s["FuryOfTheMountainConeDegrees"] = p.Value(g.Level, "bear_fury_of_the_mountain_front_facing_cone_angle")
	s["FuryOfTheMountainAftershockMultiplier"] = 1 + p.Value(g.Level, "active_skill_aftershock_damage_+%_final")/100
	const rageOnHit = "gain_x_rage_on_attack_hit"
	rage := math.Floor(p.Value(g.Level, rageOnHit) + a.QualityBonus(g.Quality, rageOnHit))
	s["FuryOfTheMountainRageOnHit"] = rage
	r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
	r.Modifiers.Add("RageOnMeleeHit", modifier.Base, rage, source)
	warn(r, source, "Оценён прямой удар. Показаны базовые затраты удержания и параметры расселин. Частота ударов, положение расселин и повторные сотрясения пока не рассчитаны.")
}
