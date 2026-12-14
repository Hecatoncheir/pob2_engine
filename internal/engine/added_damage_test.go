package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"testing"
)

func TestFlatAttackDamage(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Iron Ring", Slots: []string{"Ring 1"}, Item: clientmeta.Item{ID: "ring"}})
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Iron Ring\nAdds 2 to 4 Physical Damage to Attacks\nДобавляет от 4 до 6 урона от огня к атакам\nAdds 6 to 10 Chaos Damage to Attacks"})
	m.Slots["Ring 1"] = 3
	m.Items[0].Raw += "\nAdds 8 to 12 Cold Damage\nAdds 5 to 9 Physical Damage\nPhysical Damage: 10-20 (augmented)"
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["customMods"] = build.ConfigValue{Value: "100% increased Fire Damage"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"WeaponPhysicalMin": 10, "PhysicalAverage": 18 * .86, "ColdAverage": 10 * .86, "FireAverage": 10 * .86, "ChaosAverage": 8 * .86, "AverageDamage": 46 * .86})
	m.WeaponSet = 2
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"WeaponPhysicalMin": 18, "PhysicalAverage": 30 * .86, "FireAverage": 10 * .86})
	if r.Stats["ColdAverage"] != 0 {
		t.Fatal("Предыдущий набор влияет на урон")
	}
}

func TestFlatAttackConversion(t *testing.T) {
	w, m := maceBuild(t)
	id := "Metadata/Items/Gems/SkillGemLightningArrow"
	w.Gems = []gem{{ID: id}}
	w.Items = append(w.Items, baseItem{Name: "Crude Bow", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/Bows/FourBow1", Weapon: [4]int{6, 10, 833, 500}}})
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Items[0].Raw = "Crude Bow\nAdds 1 to 3 Physical Damage to Attacks\nAdds 2 to 4 Lightning Damage"
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"PhysicalAverage": 2 * 1.53, "LightningAverage": 11 * 1.53, "AverageDamage": 13 * 1.53})
}
func TestUnknownRange(t *testing.T) {
	for _, line := range []string{"Adds 5 to 2 Fire Damage to Attacks", "Adds 1 to 3 Lightning Damage to Spells", "Adds 1 to 4 Cold Damage", "Adds 10 to 19 Fire Damage to Attacks while moving"} {
		if attackRange(unsupportedLine{Line: line}, false) != nil {
			t.Fatal(line)
		}
	}
}

func TestOneItemOneContribution(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Iron Ring", Slots: []string{"Ring 1", "Ring 2"}, Item: clientmeta.Item{ID: "ring"}})
	item := characterItem{BaseType: "Iron Ring", RuneMods: []string{"Adds 3 to 5 Fire Damage to Attacks"}, SocketedItems: []characterItem{{ExplicitMods: []string{"Adds 3 to 5 Fire Damage to Attacks"}}}}
	m.Items = append(m.Items, build.Item{ID: 3, Raw: item.rawText()})
	m.Slots["Ring 1"] = 3
	m.Slots["Ring 2"] = 3
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FireAverage": 4 * .86 * 1.05})
	for _, v := range r.Issues {
		if v.Path == "item.3.Ring 2" {
			return
		}
	}
	t.Fatal("Отсутствует диагностика повторной установки предмета")
}
