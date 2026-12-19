package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func hollowFocusBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Test Talisman", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/Talismans/Talisman1", Weapon: [4]int{6, 10, 690, 500},
	}})
	g := rotationGem("SkillGemAscendancyHollowFocus", 10)
	g.ID = "Metadata/Items/Gem/SkillGemAscendancyHollowFocus"
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Level = 90
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["useEnemyArmour"] = build.ConfigValue{Value: "false"}
	return w, m
}

func TestHollowFocusSingleWave(t *testing.T) {
	w, m := hollowFocusBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 165, "AverageDamage": 13.5, "BaseSkillRadius": 23, "BaseSecondaryRadius": 30,
		"SpectralBellBaseInterval": 2.55, "SpectralBellBaseDuration": 21,
		"SpectralBellLimit": 3, "SpectralBellWaveCooldown": .3,
	})
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Период контактов колокола ещё не определён")
	}
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	m.Items[0].Raw = "Test Talisman"
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 237, "AverageDamage": 19, "SecondaryRadius": 26, "SpectralBellBaseInterval": 2.05,
	})
}

func TestHollowFocusRequiresMeleeWeapon(t *testing.T) {
	w, m := hollowFocusBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Test Wand", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/Wands/TestWand", Weapon: [4]int{6, 10, 690, 500},
	}})
	m.Items[0].Raw = "Test Wand"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Жезл не подходит")
	}
}
