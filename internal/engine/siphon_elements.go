package engine

import "github.com/Hecatoncheir/pob2_engine/internal/calculation"

func siphonElements(r *calculation.Result, value func(string) float64, source string) {
	s := r.Stats
	s["SiphonFireChancePct"] = value("infusion_remnants_%_chance_to_spawn_fire_infusion_on_igniting_an_enemy")
	s["SiphonColdChancePct"] = value("infusion_remnants_%_chance_to_spawn_cold_infusion_on_freezing_an_enemy")
	s["SiphonLightningChancePct"] = value("infusion_remnants_%_chance_to_spawn_lightning_infusion_on_shocking_an_enemy")
	s["SiphonPickupRangePct"] = value("remnant_pickup_range_+%")
	warn(r, source, "Оценено число сгустков насыщения от состояний на основной цели. Подбор этих сгустков и расход насыщения остаются вне расчёта.")
}

func siphonRemnant(s map[string]float64, element string, applications, chance float64) {
	if chance > 0 && applications > 0 {
		s["Siphon"+element+"ExpectedRemnants"] += applications * min(100, chance) / 100
	}
}

func (f *fight) siphonHit(g *damageGroup, prior float64, frozen bool) {
	s := f.gems.stats
	if g.minion || s["SiphonFireChancePct"] == 0 {
		return
	}
	if frozen {
		siphonRemnant(s, "Cold", 1, s["SiphonColdChancePct"])
	}
	ignited, _ := g.damage.IgniteWindow(prior)
	shocked, _ := g.damage.ShockWindow()
	siphonRemnant(s, "Fire", ignited, s["SiphonFireChancePct"])
	siphonRemnant(s, "Lightning", shocked, s["SiphonLightningChancePct"])
}
