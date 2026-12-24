package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type affinityValue struct {
	affinityRule
	amount float64
	source string
}

type affinityPlan []affinityValue

func (v affinityValue) add(r *calculation.Result) {
	for stat := range strings.FieldsSeq(v.stats) {
		r.Modifiers.Add(stat, v.kind, v.amount, v.source)
		r.Stats["AffinityBonus."+stat] += v.amount
	}
}

func (p affinityPlan) apply(m build.Model, r *calculation.Result, flags native.Conditions) {
	if r.Stats["AffinitySteps"] == 0 {
		return
	}
	active := func(key string) bool { return flags[key] || m.Config[key].Value == "true" }
	if active("lowLife") && r.Modifiers.Resolve("FullLifeWhileLow", nil).Known {
		flags["fullLife"], flags["notFullLife"] = true, false
	}
	if active("lowMana") && r.Modifiers.Resolve("FullManaWhileLow", nil).Known {
		flags["fullMana"], flags["notFullMana"] = true, false
	}
	if pct := r.Modifiers.Resolve("ChillDamagePerSecond", nil).Base; pct > 0 {
		r.Modifiers.Add("TargetTaken", modifier.Base, min(10, pct*math.Floor(configured(m, "chilledSeconds", 0))), "affinity.chill")
	}
	if step := r.Modifiers.Resolve("EvasionPerLightningHit", nil).Base; step > 0 {
		r.Modifiers.Add("Evasion", modifier.Base, step*math.Floor(configured(m, "recentLightningDamage", 0)/50), "affinity.lightning")
	}
	if active("spellSkill") && configured(m, "baseDefiler", 0) > 0 && r.Modifiers.Resolve("BoneBuffEffect", nil).Known {
		pct := r.Modifiers.Resolve("BoneBuffEffect", nil).Apply(10, modifier.Exact)
		r.Modifiers.Add("Damage.physical", modifier.More, pct, "affinity.defiler")
	}
	for _, v := range p {
		if affinityEnabled(v.condition, m, r, active) {
			v.add(r)
		}
	}
}

func affinityEnabled(key string, m build.Model, r *calculation.Result, active func(string) bool) bool {
	switch key {
	case "activeBlockedRecently":
		return active("blockedRecently") || active(key)
	case "openingBlow":
		return active(key) || m.Config["combatMode"].Value == "opening"
	case "ambush":
		return active("ambushing") || active(key)
	case "enemyCursed":
		return active("enemyCursedByYou") || active(key)
	case "allyInPresence":
		return active("allyNearby") || active(key)
	case "notCastRecently":
		return !active("castRecently")
	case "notRolledRecently":
		return !active("rolledRecently")
	case "curseSkill":
		return clientmeta.HasTag(primaryGem(m).ID, "Curse")
	case "totemActive":
		return active("hasTotem") || active(key) || configured(m, "activeTotems", 0) > 0
	case "rareOrUnique":
		return active(key) || active("enemyRare") || active("enemyUnique")
	default:
		return affinityDefence(key, m, r, active)
	}
}

func affinityDefence(key string, m build.Model, r *calculation.Result, active func(string) bool) bool {
	switch key {
	case "allEvasion":
		return allAffinityArmour(m, r, "Evasion")
	case "allShield":
		return allAffinityArmour(m, r, "EnergyShield")
	case "maximumRage":
		return active(key) || configured(m, "currentRage", 0) >= 30+r.Modifiers.Resolve("MaxRageBonus", nil).Base
	}
	return active(key)
}

func allAffinityArmour(m build.Model, r *calculation.Result, stat string) bool {
	found := false
	for _, slot := range []string{"Helmet", "Body Armour", "Gloves", "Boots"} {
		if m.Slots[slot] == 0 {
			continue
		}
		found = true
		key := slot + "Item" + stat
		if stat == "EnergyShield" {
			key = slot + "ItemES"
		}
		if slot == "Body Armour" {
			key = "BodyBase" + stat
		}
		if r.Modifiers.Resolve(key, nil).Base <= 0 {
			return false
		}
	}
	return found
}
