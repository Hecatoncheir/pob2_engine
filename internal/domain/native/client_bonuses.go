package native

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Источники с шагом зависят от итоговых характеристик. Пересчитываем
// после обхода всего дерева, чтобы порядок выбора узлов не влиял на итог.
func (r *Result) clientBonuses() {
	base := func(k string) float64 { return r.Modifiers.Resolve(k, nil).Base }
	attribute := func(k string) float64 { return r.Modifiers.Resolve(k, nil).Apply(0, modifier.Nearest) }
	str, dex, intel := attribute("Str"), attribute("Dex"), attribute("Int")
	r.derive("SpellPerTenStrength", "Damage.spell", modifier.Increase, math.Floor(str/10))
	r.derive("LifePerFourDex", "LifeBonus", modifier.Base, math.Floor(dex/4))
	r.derive("StunPerDex", "StunThreshold", modifier.Base, dex)
	r.derive("AccuracyPerStrength", "Accuracy", modifier.Base, str)
	r.derive("DamagePerFifteenStr", "Damage", modifier.Increase, math.Floor(str/15))
	r.derive("DamagePerFiveLowest", "Damage", modifier.Increase, math.Floor(min(str, dex, intel)/5))
	r.derive("AttackSpeedPerTwentyDex", "Speed.attack", modifier.Increase, min(12, math.Floor(dex/20)))
	r.derive("AttackDamagePer75Shield", "Damage.attack", modifier.Increase, math.Floor((base("ShieldItemArmour")+base("ShieldItemEvasion"))/75))
	r.derive("ShieldPerEightHelmet", "EnergyShield", modifier.Base, math.Floor(base("HelmetItemArmour")/8))
	r.derive("EvasionPerGloveArmour", "Evasion", modifier.Base, base("GlovesItemArmour"))
	r.derive("LifeFromBodyShield", "LifeBonus", modifier.Base, base("BodyBaseEnergyShield")/100)
	r.derive("StunFromHelmet", "StunThreshold", modifier.Base, min(base("HelmetItemArmour"), base("HelmetItemEvasion")))
	r.derive("AilmentFromBoots", "AilmentThreshold", modifier.Base, min(base("BootsItemArmour"), base("BootsItemEvasion")))
	if bonus := r.Modifiers.Resolve("BodyShield", nil).Increased; bonus != 0 {
		r.Modifiers.Add("ShieldFromSlots", modifier.Base, base("BodyBaseEnergyShield")*bonus/100, "defence.body")
	}
	if bonus := r.Modifiers.Resolve("BootsArmour", nil).MoreFactor; bonus != 1 {
		r.Modifiers.Add("Armour", modifier.Base, base("BootsItemArmour")*(bonus-1), "defence.boots")
	}
	r.defenceCounters()
	r.rageBonuses()
	r.blockBonuses()
}

func (r *Result) derive(key, stat, kind string, factor float64) {
	if factor == 0 {
		return
	}
	for _, m := range r.Modifiers {
		if m.Stat == key && m.Kind == modifier.Base {
			r.Modifiers.Add(stat, kind, m.Value*factor, m.Source)
		}
	}
}

var rageScaling = []struct {
	key, stat string
	step      float64
}{
	{"StunPerRage", "StunThreshold", 1},
	{"FirePerRage", "Damage.fire", 1},
	{"SpellDamagePerRage", "Damage.spell", 1},
	{"ArmourPerRage", "Armour", 1},
	{"TotemDamagePerRage", "TotemDamage", 1},
	{"TotemStunPerRage", "TotemStunBuildup", 1},
	{"MinionDamagePerRage", "MinionDamage", 1},
	{"MinionAttackSpeedPerFiveRage", "MinionAttackSpeed", 5},
}

func (r *Result) rageBonuses() {
	rage := r.Modifiers.Resolve("CurrentRage", nil)
	active := false
	cap := max(0, 30+r.Modifiers.Resolve("MaxRageBonus", nil).Base)
	for _, rule := range rageScaling {
		if !r.Modifiers.Resolve(rule.key, nil).Known {
			continue
		}
		if !active {
			r.Modifiers.Add("UsesRage", modifier.Base, 1, "tree.rage")
			active = true
		}
		if !rage.Known {
			r.needsRage = true
			return
		}
		r.derive(rule.key, rule.stat, modifier.Increase, math.Floor(min(cap, max(0, rage.Base))/rule.step))
	}
}

func (r *Result) blockBonuses() {
	if !r.Modifiers.Resolve("DamagePerBlock", nil).Known && !r.Modifiers.Resolve("ShieldDamagePer2Block", nil).Known {
		return
	}
	stats := map[string]float64{}
	Encounter{Conditions: r.conditions}.block(stats, r.Modifiers)
	r.derive("DamagePerBlock", "Damage", modifier.Increase, stats["BlockChance"])
	if r.conditions["shieldSkill"] {
		r.derive("ShieldDamagePer2Block", "Damage", modifier.Increase, math.Floor(stats["BlockChance"]/2))
	}
}

func (r *Result) shareClientBonuses() {
	if r.Modifiers.Resolve("BowProjectileDamage", nil).Known {
		r.Modifiers.Add("Damage.attack", modifier.Increase, r.Modifiers.Resolve("ProjectileSpeed", nil).Increased, "tree.bow")
	}
	if r.Modifiers.Resolve("BlindImmune", nil).Known {
		r.Modifiers = slices.DeleteFunc(r.Modifiers, func(v modifier.Modifier) bool { return v.Source == "config.blinded" })
	}
}
