package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const uniqueRendingDash = "UniqueRendingDashPlayer"

func uniqueRendingDashStats(r *calculation.Result, g build.Gem, source string) {
	p := clientmeta.Actions(g.ID)[0].Root.Parts[0]
	if p.Has("cannot_cause_bleeding") {
		r.Modifiers.Add("CannotBleed", modifier.Base, 1, source)
	}
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["RendingDashHits"] = 1
	s["RendingDashRangeMetres"] = p.Value(g.Level, "base_melee_dash_range") / 10
	s["RendingDashWindMorePct"] = p.Value(g.Level, "active_skill_consume_wind_blade_with_magnitude_+%_final_on_hit")
	s["RendingDashWindsPerUse"] = p.Value(g.Level, "gain_cooldown_charge_after_activating_x_wind_blades")
	s["RendingDashBloodToLifeLossPct"] = p.Value(g.Level, "sword_dash_%_consumed_blood_loss_to_deal_as_life_loss")
	warn(r, source, "Показан один прямой удар рывком. Источник выдачи особой версии умения, активация Клинков ветра, потеря здоровья от кровопотери и добивание требуют проверки.")
}
