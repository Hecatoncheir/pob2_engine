package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const (
	oilBarrageGem       = "Metadata/Items/Gem/SkillGemOilBarrage"
	oilBarrageAction    = "OilBarragePlayer"
	oilBarrageEmpowered = "OilBarrageEmpoweredPlayer"
)

func oilBarrageStats(r *calculation.Result, g build.Gem, source, id string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["BaseSkillRadius"] = p.Value(g.Level, "active_skill_base_area_of_effect_radius")
	s["OilBarrageProjectiles"] = p.Value(g.Level, "base_number_of_projectiles")
	s["ChannelBaseManaPerMinute"] = a.Timing(g.Level).Cost["ManaPerMinute"]
	if id == oilBarrageEmpowered {
		s["OilBarrageChargeInterval"] = p.Value(g.Level, "electric_spit_empowered_channel_consume_power_charge_per_X_ms") / 1000
		s["OilBarrageSecondaryExplosionLimit"] = p.Value(g.Level, "electric_spit_maximum_secondary_explosions")
	} else {
		const exposure = "skill_base_oil_exposure_-_to_total_elemental_resistance"
		s["OilBarrageExposurePct"] = p.Value(g.Level, exposure) + a.QualityBonus(g.Quality, exposure)
		s["OilBarrageSlowPct"] = -p.Value(g.Level, "skill_base_oil_movement_speed_+%_final_to_apply")
		s["OilBarrageDuration"] = p.Value(g.Level, "base_skill_effect_duration") / 1000
	}
	warn(r, source, "Поддерживается оценка урона одного снаряда. Расход маны в минуту взят из клиента до модификаторов. Время очереди, расход зарядов, попадания нескольких снарядов и действие масла на земле пока не рассчитаны.")
}
