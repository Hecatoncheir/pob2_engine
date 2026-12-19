package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

const fungalTerrainGem = "Metadata/Items/Gems/SkillGemFungalTerrain"

func addFungalTerrain(m build.Model, r *calculation.Result, g build.Gem, source string) string {
	a := clientmeta.Actions(g.ID)[0].Root
	bed, burst := a.Parts[0], a.Parts[1]
	s := r.Stats
	s["FungalMushroomLimit"] = bed.Value(g.Level, "fungal_terrain_maximum_mushrooms")
	s["FungalMushroomsPerUse"] = bed.Value(g.Level, "fungal_terrain_number_of_mushrooms_per_use")
	s["FungalMushroomSeconds"] = bed.Value(g.Level, "base_skill_effect_duration") / 1000
	if timing := a.Timing(g.Level).Cast; timing > 0 && !r.Modifiers.Resolve("Seconds", nil).Known {
		r.Modifiers.Add("Seconds", modifier.Base, timing, source+".castTime")
	}
	addCastTime(r, g.ID, source)
	if g.StatSet != 2 {
		warn(r, source, "Показаны свойства посадки грибов. Их размещение и срок до контакта с целью требуют проверки.")
		return ""
	}
	s["FungalSporeBaseDPS"] = rules.Number("dot_per_second", burst.Value(g.Level, "fungal_terrain_spore_cloud_physical_damage_per_minute"))
	s["FungalSporeSeconds"] = burst.Value(g.Level, "base_secondary_skill_effect_duration") / 1000
	s["FungalHinderOnHitPct"] = burst.Value(g.Level, "fungal_terrain_hinder_on_hit_%")
	if m.Config["fungalMushroomContact"].Value != "true" {
		missing(r, "fungalMushroomContact", "Для оценки удара укажите взрыв гриба рядом с целью.")
		return ""
	}
	damage := clientmeta.Variants(g.ID)[g.StatSet].Damage[g.Level]
	if len(damage) != 3 {
		warn(r, source, "Для взрыва гриба нет диапазона урона этого уровня.")
		return ""
	}
	fungalBurstModifiers(m, r, g, source, bed, burst)
	warn(r, source, "Показаны один взрыв и урон одного облака при заданном контакте. Размещение грибов, пересечение облаков и срабатывания в ротации пока не рассчитаны.")
	return addGemDamage(r, damage, source)
}

func fungalBurstModifiers(m build.Model, r *calculation.Result, g build.Gem, source string, bed, burst clientmeta.Part) {
	s := r.Stats
	s["AverageHitOnly"], s["FungalMushroomHits"] = 1, 1
	if m.Config["fungalMushroomEarlyOther"].Value == "true" {
		penalty := bed.Value(g.Level, "hazard_damage_+%_final_for_first_500_ms_when_not_killed_by_self")
		r.Modifiers.Add("Damage.hit", modifier.More, penalty, source)
		s["FungalMushroomEarlyLessPct"] = -penalty
	}
	if burst.Has("is_area_damage") {
		r.Modifiers.Add("AreaSpell", modifier.Base, 1, source)
	}
	if burst.Has("spell_damage_modifiers_apply_to_skill_dot") {
		s["FungalSporeSpellDamage"] = 1
	}
	addCritical(r, burst.Critical[g.Level]/100, source)
}

func estimateFungalSpores(m build.Model, r *calculation.Result) {
	s := r.Stats
	if s["FungalMushroomHits"] == 0 || s["FungalMushroomEarlyLessPct"] > 0 || m.Config["fungalSporeContact"].Value != "true" {
		return
	}
	scope := modifier.Scope{"physical": true, "area": true, "dot": true, "spell": s["FungalSporeSpellDamage"] > 0}
	amount := r.Modifiers.Resolve("Damage", scope)
	s["FungalSporeContactDPS"] = max(0, amount.Apply(s["FungalSporeBaseDPS"], modifier.Exact))
}
