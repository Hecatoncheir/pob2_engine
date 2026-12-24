package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

// Пропуски в исходных данных не означают, что ресурс полностью израсходован.
func affinityRates(m build.Model, r *calculation.Result) {
	s := r.Stats
	if s["AffinitySteps"] == 0 {
		return
	}
	for _, v := range []struct {
		source, pool, initial, target string
		steps                         float64
	}{
		{"ManaRegenPerMissing", "Mana", "initialMana", "ManaRegenRate", 10},
		{"RechargePerMissingShield", "EnergyShield", "initialShield", "EnergyShieldRechargeRate", 20},
	} {
		total := s[v.pool]
		if total <= 0 {
			continue
		}
		current := max(0, configured(m, v.initial, total))
		n := math.Floor(v.steps * (total - current) / total)
		if n > 0 {
			addPer(&r.Modifiers, v.source, v.target, n)
		}
	}
}

func affinityDerived(m build.Model, r *calculation.Result) {
	s := r.Stats
	if s["AffinitySteps"] == 0 {
		return
	}
	mods := &r.Modifiers
	base := func(k string) float64 { return mods.Resolve(k, nil).Base }
	if step := base("CritBonusPerAccuracy"); step > 0 {
		mods.Add("CritBonus", modifier.Increase, math.Floor(s["Accuracy"]/step), "affinity.accuracy")
	}
	if bonus := base("CriticalPerCulling"); bonus > 0 {
		mods.Add("CritBonus", modifier.Increase, bonus*math.Floor(mods.Resolve("CullThreshold", nil).Increased/5), "affinity.cull")
	}
	if base("CritCull") > 0 {
		s["CriticalCullThresholdPct"] = effectiveCullThreshold(r, cullThreshold(m), 0)
	}
	if value := base("ArmourPerMissingResist"); value > 0 {
		for _, k := range []string{"Fire", "Cold", "Lightning"} {
			if s[k+"Resist"] < 50 {
				mods.Add("ElementalArmour", modifier.Base, value, "affinity."+k)
			}
		}
	}
	if pct := base("GuardFromArmour"); pct > 0 {
		total := base("BodyBaseArmour") + base("HelmetItemArmour") + base("BootsItemArmour") + base("GlovesItemArmour") + base("ShieldItemArmour")
		s["ArmourGuard"] = math.Floor(total * pct / 100)
	}
	if pct := base("ChaosAsRandomElement"); pct > 0 {
		for _, k := range []string{"Fire", "Cold", "Lightning"} {
			mods.Add("ChaosAs"+k, modifier.Base, pct/3, "affinity.chaos")
		}
	}
}

// Заряд защиты обновляется каждые восемь секунд, остаток не переносится.
func (p *defenceSeries) armourGuardHit(hit float64, s map[string]float64) float64 {
	if s["ArmourGuard"] <= 0 {
		return hit
	}
	if p.at >= p.armourGuardUntil {
		p.armourGuard = s["ArmourGuard"]
		p.armourGuardUntil = 8 * (math.Floor(p.at/8) + 1)
	}
	n := min(hit, p.armourGuard)
	p.armourGuard -= n
	s["ArmourGuardAbsorbed"] += n
	return hit - n
}
