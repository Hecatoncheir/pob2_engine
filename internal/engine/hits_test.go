package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const earthshatterID = "Metadata/Items/Gems/SkillGemEarthshatter"

func maceBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w := newSession(t)
	w.Items = []baseItem{{Name: "Wooden Club", Slots: []string{"Weapon 1", "Weapon 2"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandMaces/FourOneHandMace1", Weapon: [4]int{6, 10, 690, 500}}}}
	w.Gems = []gem{{ID: earthshatterID}}
	skill := build.Gem{ID: earthshatterID, Name: "Earthshatter", Level: 10, Enabled: true}
	return w, build.Model{
		Class: "Warrior", Level: 30, WeaponSet: 1, MainGroup: 1,
		Config: map[string]build.ConfigValue{"castSeconds": {Value: "2"}, "hitChance": {Value: "80"}},
		Groups: []build.Group{{Enabled: true, Gems: []build.Gem{skill}}},
		Items:  []build.Item{{ID: 1, Raw: "Wooden Club"}, {ID: 2, Raw: "Wooden Club\nQuality: +20%\nAdds 4 to 10 Physical Damage\n50% increased Physical Damage\n15% increased Attack Speed\n20% increased Critical Hit Chance"}},
		Slots:  map[string]int{"Weapon 1": 1, "Weapon 1 Swap": 2},
	}
}

func TestAttackSets(t *testing.T) {
	w, m := maceBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"WeaponPhysicalMin": 6, "WeaponPhysicalMax": 10, "CritChance": 4, "CritBonus": 100, "BaseManaCost": 21, "AttackDamagePct": 86, "AttackSeconds": 0.79, "HitDPS": 7 * 1.04 * 0.8 / 0.79})
	m.WeaponSet = 2
	m.Groups[0].Gems[0].StatSet = 2
	checkValues(t, modelResult(t, w, m), map[string]float64{"WeaponPhysicalMin": 18, "WeaponPhysicalMax": 36, "CritChance": 4.8, "AttackDamagePct": 277, "AttackSeconds": 0.7, "HitDPS": 75 * 1.048 * 0.8 / 0.7})
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"HitDPS": 0, "AverageDamage": 75})
}

func TestWeaponHeadersAndMissingBase(t *testing.T) {
	w, m := maceBuild(t)
	m.WeaponSet = 2
	m.Items[1].Raw += "\nФизический урон: 20–40 (увеличено)\nАтак в секунду: 1,50\nШанс критического удара: 7,5%"
	checkValues(t, modelResult(t, w, m), map[string]float64{"WeaponPhysicalMin": 20, "WeaponPhysicalMax": 40, "WeaponSpeed": 1.5, "CritChance": 6, "BaseAttackCritChance": 7.5})
	delete(m.Slots, "Weapon 1 Swap")
	if _, ok := modelResult(t, w, m).Stats["HitDPS"]; ok {
		t.Fatal("Урон неактивного оружия")
	}
	m.Slots["Weapon 1 Swap"] = 1
	m.Slots["Weapon 2 Swap"] = 2
	if _, ok := modelResult(t, w, m).Stats["HitDPS"]; ok {
		t.Fatal("Урон двух булав ошибочно рассчитан как для одной")
	}
}

func TestSpellCritical(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	m.Slots = nil
	m.Config = map[string]build.ConfigValue{"customMods": {Value: "50% increased Critical Hit Chance\n20% increased Critical Damage Bonus"}}
	m.Groups[0].Gems = m.Groups[0].Gems[:1]
	checkValues(t, modelResult(t, w, m), map[string]float64{"BaseManaCost": 20, "CritChance": 18, "CritBonus": 120, "HitDPS": 47 * 1.216 / 0.8})
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"CritChance": 0, "HitDPS": 58.75})
	m.Config["critChance"] = build.ConfigValue{Value: "10"}
	m.Config["critBonus"] = build.ConfigValue{Value: "50"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"CritChance": 10, "CritBonus": 50, "HitDPS": 47 * 1.05 / 0.8})
}
