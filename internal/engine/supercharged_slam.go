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
	s["AverageHitOnly"] = 1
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
	warn(r, source, "Показан урон одного удара с заданными стадиями. Время набора стадий и сотрясения ещё не рассчитаны, поэтому урона за секунду нет.")
}
