package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestInfernalStepFlamesAndOrosWeapon(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Twilight Longsword", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/TwoHandSwords/FourTwoHandSword12", Weapon: [4]int{100, 100, 1000, 500},
	}})
	const oro = "Rarity: UNIQUE\nOro's Sacrifice\nTwilight Longsword\nNo Physical Damage\nAdds 100 to 100 Fire Damage\nGain 12% of Damage as Extra Fire Damage per Sacrificial Flame"
	m.Items[0].Raw = oro
	skill := rotationGem("SkillGemInfernalStep", 10)
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}

	first := modelResult(t, w, m)
	checkValues(t, first, map[string]float64{
		"AttackDamagePct": 123, "AverageDamage": 158, "FireAverage": 158, "WeaponPhysicalMax": 0,
		"InfernalStepFlames": 1, "InfernalStepStrikes": 5, "InfernalStepSelfFireDamage": 400,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	m.Config["sacrificialFlames"] = build.ConfigValue{Value: "3"}
	last := modelResult(t, w, m)
	checkValues(t, last, map[string]float64{
		"AttackDamagePct": 245, "AverageDamage": 523, "FireAverage": 523,
		"InfernalStepFlames": 3, "InfernalStepStrikes": 11, "InfernalStepSelfFireDamage": 1200,
	})
	if last.Stats["FullDPS"] != 0 {
		t.Fatal("Показан DPS при неизвестной длительности повторов")
	}
	m.Items[0].Raw = "Twilight Longsword"
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Обычный меч даровал Адский шаг")
	}
}
