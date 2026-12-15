package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type auraField struct {
	key, stat, kind string
}

var auraFields = map[string][]auraField{
	"PurityOfFirePlayer":      {{"base_skill_buff_fire_damage_resistance_%_to_apply", "FireResist", modifier.Base}},
	"PurityOfIcePlayer":       {{"base_skill_buff_cold_damage_resistance_%_to_apply", "ColdResist", modifier.Base}},
	"PurityOfLightningPlayer": {{"base_skill_buff_lightning_damage_resistance_%_to_apply", "LightningResist", modifier.Base}},
	"ImpurityPlayer":          {{"base_skill_buff_chaos_damage_resistance_%_to_apply", "ChaosResist", modifier.Base}},
	"DisciplinePlayer": {
		{"base_skill_buff_total_maximum_energy_shield_+_to_apply", "EnergyShield", modifier.Base},
		{"base_skill_buff_energy_shield_recharge_rate_+%_to_apply", "EnergyShieldRechargeRate", modifier.Increase},
	},
	"TransiencePlayer": {
		{"base_skill_aura_buff_cooldown_recovery_speed_+%_to_apply", "CooldownRecovery", modifier.Increase},
		{"base_skill_aura_buff_skill_speed_+%_to_apply", "Speed", modifier.Increase},
	},
	"WarmthPlayer": {
		{"base_skill_buff_damage_taken_goes_to_life_%_to_apply", "LifeRecoup", modifier.Base},
		{"base_skill_buff_damage_taken_goes_to_mana_%_to_apply", "ManaRecoup", modifier.Base},
		{"base_skill_buff_life_regeneration_rate_per_minute_to_apply", "LifeRegenRate", modifier.Base},
		{"base_skill_buff_recoup_speed_%_to_apply", "RecoupSpeed", modifier.Increase},
	},
}

func applyAura(r *calculation.Result, g build.Gem, a clientmeta.Action, source string, fields []auraField) {
	effect := utilityModifiers(r).Resolve("AuraMagnitude", nil)
	for _, f := range fields {
		value := a.Parts[0].Value(g.Level, f.key) + a.QualityBonus(g.Quality, f.key)
		if value == 0 {
			continue
		}
		value = effect.Apply(value, modifier.Floor)
		switch f.stat {
		case "EnergyShield":
			// Бонус к итоговому щиту прибавляется после пересчёта экипировки.
			r.Stats[f.stat] += value
		case "LifeRegenRate":
			value /= 60
			r.Modifiers.Add(f.stat, f.kind, value, source)
		default:
			r.Modifiers.Add(f.stat, f.kind, value, source)
		}
		r.Stats[a.ID+f.stat] = value
	}
}
