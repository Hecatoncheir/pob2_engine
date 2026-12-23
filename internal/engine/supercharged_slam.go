package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	superchargedSlamAction       = "SuperchargedSlamPlayer"
	superchargedSlamStageQuality = "channelled_slam_max_stages_from_quality"
)

func superchargedSlamStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	part := a.Parts[0]
	channelStats(m, r, g, a)
	s := r.Stats

	s["FixedAttackSeconds"] = a.Timing(g.Level).Base
	s["ChannelEndSeconds"] = part.Value(g.Level, "channel_skill_end_animation_duration_override_ms") / 1000
	limit := part.Value(g.Level, "channelled_slam_max_stages") + math.Floor(a.QualityBonus(g.Quality, superchargedSlamStageQuality))
	more := part.Value(g.Level, "channelled_slam_damage_+%_final_per_stage")
	stages := min(limit, max(0, math.Floor(configured(m, "superchargedSlamStages", 0))))
	s["SuperchargedSlamStageLimit"], s["SuperchargedSlamMorePerStage"] = limit, more
	s["SuperchargedSlamStages"] = stages
	if stages > 0 {
		r.Modifiers.Add("Damage.hit", modifier.More, stages*more, source)
	}
	wave := a.Parts[1]
	s["SlamWaveDelay"] = wave.Value(g.Level, "aftershock_delay_ms") / 1000
	s["SlamImpactRadius"] = part.Value(g.Level, areaRadius) / 10
	s["SlamWaveRadius"] = (part.Value(g.Level, areaRadius) + wave.Value(g.Level, areaRadius)) / 10
	s["SlamWaveGrowth"] = wave.Value(g.Level, "aftershock_radius_+_per_previous_aftershock") / 10
	s["SlamOffset"] = configured(m, "chainImpactOffset", 0)
	hold := max(s["ChannelMinSeconds"], s["FixedAttackSeconds"]*stages)
	s["ChannelHeldSeconds"] = max(hold, s["ChannelHeldSeconds"])
	assumption(r, source, "Время набора выбранных стадий оценено по фиксированному времени атаки. Более долгое удержание можно указать в условиях. Мана списывается за удержание. После удара каждая стадия даёт по одной волне.")

}

// Волны могут попасть после начала следующего замаха, но не дают
// новой стадии и не вызывают дополнительные волны повторно.
func (f *fight) slamWaves(g *damageGroup, factor float64) {
	s := g.damage.Stats
	if s["SuperchargedSlamStages"] <= 0 {
		return
	}
	scale := areaScale(g.damage.Mods, 0, 0)
	for i := range int(s["SuperchargedSlamStages"]) {
		at := f.now + float64(i+1)*s["SlamWaveDelay"]
		if at > f.seconds+timeEpsilon {
			break
		}
		radius := (s["SlamWaveRadius"] + float64(i)*s["SlamWaveGrowth"]) * scale
		if radius+timeEpsilon < s["SlamOffset"] {
			continue
		}
		f.queueAttack(scheduledAttack{at: at, event: func(f *fight) {
			g.aftershocks++
			f.gems.add("SuperchargedSlamWaves", 1)
			f.extraStrike(g, factor*g.aftershockFactor())
			f.placeAftershockGround(g)
		}})
	}
}

func (g *damageGroup) slamImpact() bool {
	s := g.damage.Stats
	if s["SlamOffset"] <= 0 {
		return true
	}
	return s["SlamOffset"] <= s["SlamImpactRadius"]*areaScale(g.damage.Mods, 0, 0)+timeEpsilon
}
