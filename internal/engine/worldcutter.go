package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const worldcutterAction = "WorldcutterPlayer"

func worldcutterStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	strike, blood, sand := a.Parts[0], a.Parts[1], a.Parts[2]
	channelStats(m, r, g, a)
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["FixedAttackSeconds"] = a.Timing(g.Level).Base
	limit := strike.Value(g.Level, "sword_slam_maximum_number_of_stages")
	more := strike.Value(g.Level, "world_cutter_damage_+%_final_per_additional_stage")
	stages := min(limit, max(1, configured(m, "worldcutterStages", 1)))
	s["WorldcutterStageLimit"], s["WorldcutterStages"], s["WorldcutterMorePerAdditionalStage"] = limit, stages, more
	s["WorldcutterRangePerStage"] = strike.Value(g.Level, "world_cutter_melee_range_+_per_stage") / 10
	s["WorldcutterBloodBaseDamagePerSecond"] = blood.Value(g.Level, "base_physical_damage_to_deal_per_minute") / 60
	s["WorldcutterBloodDuration"] = blood.Value(g.Level, "base_skill_effect_duration") / 1000
	s["WorldcutterBloodRadius"] = blood.Value(g.Level, "active_skill_base_area_of_effect_radius") / 10
	s["WorldcutterSandAttackPct"] = sand.Damage[g.Level] / 100
	s["WorldcutterSandDuration"] = sand.Value(g.Level, "base_skill_effect_duration") / 1000
	s["WorldcutterSandHitInterval"] = sand.Value(g.Level, "world_cutter_sand_hit_frequency_ms") / 1000
	if stages > 1 {
		r.Modifiers.Add("Damage.hit", modifier.More, (stages-1)*more, source)
	}
	warn(r, source, "Оценён прямой удар с заданным числом стадий. Показаны базовые параметры кровавой земли и стены ветра. Время набора стадий, площадь удара и эффекты стоек в ротации пока не рассчитаны.")
}
