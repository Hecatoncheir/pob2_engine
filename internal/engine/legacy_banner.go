package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const legacyAction = "EnduringLegacyReservationPlayer"

var legacyFields = map[string][]auraField{
	"WarBannerPlayer": {
		{"base_skill_buff_attack_damage_+%_final_to_apply", "Damage.attack", modifier.More},
		{"base_skill_buff_banner_attack_speed_+%_to_apply", "Speed.attack", modifier.Increase},
		{"base_skill_buff_banner_accuracy_+%_to_apply", "Accuracy", modifier.Increase},
	},
	"DefianceBannerPlayer": {
		{"base_skill_buff_armour_evasion_+%_final_to_apply", "Armour", modifier.More},
		{"base_skill_buff_armour_evasion_+%_final_to_apply", "Evasion", modifier.More},
		{"base_skill_buff_movement_speed_+%_to_apply", "MovementSpeed", modifier.Increase},
	},
	"DreadBannerPlayer": {
		{"base_skill_buff_additional_maximum_all_elemental_resistances_%_to_apply", "FireResistMax", modifier.Base},
		{"base_skill_buff_additional_maximum_all_elemental_resistances_%_to_apply", "ColdResistMax", modifier.Base},
		{"base_skill_buff_additional_maximum_all_elemental_resistances_%_to_apply", "LightningResistMax", modifier.Base},
		{"base_skill_buff_ailment_threshold_+%_final_to_apply", "ElementalAilmentThreshold", modifier.More},
		{"base_skill_buff_flask_charge_per_min_to_apply", "FlaskRegen", modifier.Base},
	},
}

// Здесь у знамени нет установки, времени действия и расхода славы.
// Штрафы берутся с уровня метакамня, сами бонусы с уровня вложенного знамени.
func applyLegacy(r *calculation.Result, group []build.Gem, index int, support clientmeta.Part) {
	seen := map[string]bool{}
	for i, g := range group[1:] {
		if !g.Enabled {
			continue
		}
		source := gemSource(index, i+2, g)
		action, ok := legacyBanner(g.ID)
		if !ok {
			warn(r, source, "Для этой вставки в «Долговечное наследие» эффект не рассчитан.")
			continue
		}
		if seen[action.ID] {
			warn(r, source, "Одинаковые ауры знамён не складываются.")
			continue
		}
		seen[action.ID] = true
		applyLegacyBanner(r, action, g, support, group[0].Level, source)
	}
	if len(seen) == 0 {
		missing(r, gemSource(index, 1, group[0]), "Для «Долговечного наследия» нужно включить хотя бы одно вложенное знамя.")
	}
}

func legacyBanner(id string) (clientmeta.Action, bool) {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 || len(chains[0].Linked) != 1 {
		return clientmeta.Action{}, false
	}
	a := chains[0].Linked[0]
	return a, len(a.Parts) == 1 && legacyFields[a.ID] != nil
}

func applyLegacyBanner(r *calculation.Result, a clientmeta.Action, g build.Gem, support clientmeta.Part, level int, source string) {
	mods := utilityModifiers(r)
	effect := mods.Resolve("AuraMagnitude", nil)
	banner := mods.Resolve("BannerAuraMagnitude", nil)
	effect.Increased += banner.Increased
	effect.MoreFactor *= banner.MoreFactor * (1 + support.Value(level, "enduring_legacy_aura_effect_+%_final")/100)
	radius := a.Parts[0].Value(g.Level, areaRadius)
	r.Stats[a.ID+"AuraRadiusMetres"] = radius * areaScale(mods, 0, support.Value(level, "enduring_legacy_banner_area_of_effect_+%_final")) / 10
	for _, f := range legacyFields[a.ID] {
		value := effect.Apply(a.Parts[0].Value(g.Level, f.key), modifier.Floor)
		if f.stat == "FlaskRegen" {
			for _, pool := range []string{"Life", "Mana"} {
				r.Modifiers.Add(pool+f.stat, f.kind, value/60, source)
			}
		} else {
			r.Modifiers.Add(f.stat, f.kind, value, source)
		}
		r.Stats[a.ID+f.stat] = value
	}
	if a.ID == "DefianceBannerPlayer" {
		r.Stats["Armour"], r.Stats["Evasion"] = native.ArmourAndEvasion(r.Modifiers)
	}
}
