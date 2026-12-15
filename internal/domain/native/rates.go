package native

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Rates использует максимальные ресурсы до резервирования. Скорость
// перезарядки щита действует только после её начала.
func Rates(level int, stats map[string]float64, mods *modifier.List) {
	c := clientmeta.Rates()
	mods.Add("Accuracy", modifier.Base, float64(max(0, level-1))*c.AccuracyPerLevel, "level")
	mods.Add("Accuracy", modifier.Base, stats["Dex"]*c.AccuracyPerDexterity*mods.Resolve("InherentBonus", nil).Apply(1, modifier.Exact), "attribute.Dex")
	if ratio := mods.Resolve("AccuracyFromInt", nil); ratio.Known {
		mods.Add("Accuracy", modifier.Base, stats["Int"]*ratio.Base/100, "attribute.Int")
	}
	stats["Accuracy"] = max(0, mods.Resolve("Accuracy", nil).Apply(0, modifier.Floor))
	if mana, ok := stats["Mana"]; ok {
		if !mods.Resolve("NoInherentManaRegen", nil).Known {
			mods.Add("ManaRegenRate", modifier.Base, mana*c.ManaPerMinutePct/6000, "client.character")
		}
		if pct := mods.Resolve("ManaRegenFromLife", nil).Base; pct > 0 {
			mods.Add("ManaRegenRate", modifier.Base, stats["Life"]*pct/100, "tree.soulless")
		}
		stats["ManaRegenPerSecond"] = regeneration(*mods, "Mana", mana) * mods.Resolve("ManaRecovery", nil).Apply(1, modifier.Exact)
	}
	if life, ok := stats["Life"]; ok {
		stats["LifeRegenPerSecond"] = regeneration(*mods, "Life", life) * mods.Resolve("LifeRecovery", nil).Apply(1, modifier.Exact)
	}
	if es, ok := stats["EnergyShield"]; ok {
		mods.Add("EnergyShieldRechargeRate", modifier.Base, es*c.ShieldPerMinutePct/6000, "client.character")
		stats["EnergyShieldRechargeDelay"] = max(0, c.ShieldDelaySeconds+mods.Resolve("ShieldDelay", nil).Base) / mods.Resolve("EnergyShieldRechargeStart", nil).Apply(1, modifier.Exact)
		stats["EnergyShieldRechargePerSecond"] = max(0, mods.Resolve("EnergyShieldRechargeRate", nil).Apply(0, modifier.Exact))
	}
	for _, name := range rateBonuses {
		stats[name+"Pct"] = mods.Resolve(name, nil).Increased
	}
}

func regeneration(mods modifier.List, pool string, maximum float64) float64 {
	pct := mods.Resolve(pool+"RegenPct", nil).Base
	rate := mods.Resolve(pool+"RegenRate", nil)
	return max(0, rate.Apply(maximum*pct/100, modifier.Exact))
}

// Это суммы увеличений. Базовые параметры конкретного приспешника и
// фактическая скорость перемещения персонажа здесь не вычисляются.
var rateBonuses = []string{
	"ManaRegenRate", "LifeRegenRate", "EnergyShieldRechargeRate", "EnergyShieldRechargeStart",
	"MovementSpeed", "ProjectileSpeed", "SkillDuration", "CooldownRecovery",
	"MinionDamage", "MinionAttackSpeed", "MinionCastSpeed", "MinionMovementSpeed", "MinionLife", "MinionCritBonus",
}
