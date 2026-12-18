package engine

import (
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Изолируем усиления одного входящего удара от базовой панели персонажа.
func (f *fight) armourForHit(s map[string]float64) func() {
	v := &f.gems.standards
	armour, evasion := v.armour.at(f.now), v.evasion.at(f.now)
	pct := v.plate.armourPct(f.now)
	regulation := f.charges.defenceBonus()
	if armour+evasion+pct+regulation == 0 {
		return func() {}
	}
	mods := slices.Clone(v.mods)
	mods.Add("Armour", modifier.Base, armour, "standard.karui")
	mods.Add("Evasion", modifier.Base, evasion, "standard.maraketh")
	mods.Add("Armour", modifier.More, pct, "scavengedPlating")
	mods.Add("Armour", modifier.More, regulation, "skill.ChargeRegulation")
	mods.Add("Evasion", modifier.More, regulation, "skill.ChargeRegulation")
	t := maps.Clone(s)
	t["Armour"], t["Evasion"] = native.ArmourAndEvasion(mods)
	v.encounter.Apply(v.level, t, mods)
	s["PeakTemporaryArmour"] = max(s["PeakTemporaryArmour"], t["Armour"])
	s["PeakTemporaryEvasion"] = max(s["PeakTemporaryEvasion"], t["Evasion"])
	s["ExpectedDamagePreventedByBuffs"] += s["EstimatedAverageHitTaken"] - t["EstimatedAverageHitTaken"]
	return swapDefence(s, t)
}

func swapDefence(s, temporary map[string]float64) func() {
	original := map[string]float64{}
	for _, key := range []string{"Armour", "Evasion", "EvadeChance", "EstimatedHitTaken", "EstimatedPhysicalHitTaken", "EstimatedChaosHitTaken", "EstimatedFireHitTaken", "EstimatedColdHitTaken", "EstimatedLightningHitTaken", "PhasedDamage"} {
		if _, exists := s[key]; exists {
			original[key] = s[key]
			s[key] = temporary[key]
		}
	}
	return func() { maps.Copy(s, original) }
}
