package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	bladeVortexGem    = "Metadata/Items/Gem/SkillGemBladeVortex"
	bladeVortexAction = "BladeVortexPlayer"
)

func (c *Calculator) addBladeVortex(m build.Model, r *calculation.Result, g build.Gem, source string, attacks []clientmeta.Attack, index int) string {
	main, off := c.held(m, "Weapon 1"), c.held(m, "Weapon 2")
	if !attackEquipment(m, main, off, "dagger", g.ID) {
		reportAttackWeapon(r, source, "dagger", main, off)
		return ""
	}
	if index >= len(attacks) {
		warn(r, source, "Не найдена выбранная часть «Вихря клинков».")
		return ""
	}
	bladeVortexStats(m, r, g, source, off.matchesWeapon("dagger"))
	if index > 0 {
		return ""
	}
	if attacks[index].Damage[g.Level] <= 0 {
		warn(r, source, "Для извлечения «Вихря клинков» нет данных этого уровня.")
		return ""
	}
	if !inImpaleExtractionRange(m, r, source, "Вихря клинков", r.Stats["BladeVortexExtractionRadius"]) {
		return ""
	}
	return armedHit(m, r, source, g, attacks[index], index, main, off)
}

func inImpaleExtractionRange(m build.Model, r *calculation.Result, source, name string, radius float64) bool {
	if configured(m, "enemyImpales", 0) < 1 {
		missing(r, "enemyImpales", "Для оценки удара извлечения нужен прокол на цели.")
		return false
	}
	area := r.Modifiers.Resolve("SkillArea", nil).Apply(1, modifier.Exact)
	reach := radius * math.Sqrt(max(0, area)) / 10
	if configured(m, "enemyDistance", 0) > reach+timeEpsilon {
		diagnostic(r, "info", source, "Цель за пределами области извлечения «"+name+"».")
		return false
	}
	return true
}

func bladeVortexStats(m build.Model, r *calculation.Result, g build.Gem, source string, dual bool) {
	a := clientmeta.Actions(g.ID)[0].Root
	extraction, blade := a.Parts[0], a.Parts[1]
	channelStats(m, r, g, a)
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["BladeVortexExtractionRadius"] = extraction.Value(g.Level, "active_skill_base_area_of_effect_radius")
	s["BladeVortexOrbitRadius"] = blade.Value(g.Level, "active_skill_base_secondary_area_of_effect_radius")
	s["BladeVortexRotationDegreesPerSecond"] = blade.Value(g.Level, "blade_vortex_blade_rotation_degrees_per_second")
	s["BladeVortexLimit"] = blade.Value(g.Level, "blade_vortex_number_of_segments")
	const durability = "blade_vortex_maximum_number_of_hits_per_blade"
	s["BladeVortexDurability"] = blade.Value(g.Level, durability) + math.Floor(a.QualityBonus(g.Quality, durability))
	s["BladeVortexNormalMagicDurabilityCostPct"] = 100 + blade.Value(g.Level, "blade_vortex_blade_hits_vs_normal_and_magic_monsters_use_+%_durability")
	s["BladeVortexExtraImpaleMorePct"] = blade.Value(g.Level, "blade_vortex_damage_+%_final_per_additional_impale_extracted")
	if dual {
		s["BladeVortexDualSpeedMorePct"] = extraction.Value(g.Level, "active_skill_attack_speed_+%_final_while_dual_wielding")
	}
	r.Modifiers.Add("CannotImpale", modifier.Base, 1, source)
	warn(r, source, "Показан базовый удар извлечения по цели с проколом без хранимого урона прокола. Орбита оружия и извлечённых клинков, взаимодействие с трупами и поддержание в ротации пока не рассчитаны.")
}
