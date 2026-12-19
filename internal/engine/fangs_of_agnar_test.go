package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func fangsOfAgnarBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Vampiric Longsword", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/TwoHandSwords/FourTwoHandSword3", Weapon: [4]int{10, 20, 800, 500},
	}})
	g := rotationGem("SkillGemFangsOfAgnar", 10)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Items[0].Raw = "Rarity: UNIQUE\nAgnar\nVampiric Longsword"
	m.Level = 90
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	return w, m
}

func TestFangsOfAgnarFinalImpact(t *testing.T) {
	w, m := fangsOfAgnarBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 308, "AverageDamage": 46, "ConversionPct": 70,
		"AgnarCrystalAttackPct": 51, "AgnarSlashAttackPct": 144, "AgnarWallLife": 1100,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 612, "AverageDamage": 92, "SkillRadius": 50 * math.Sqrt(1.2),
		"AgnarCrystalAttackPct": 102, "AgnarSlashAttackPct": 234,
	})
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Период последовательности пока не подтверждён")
	}
}

func TestFangsOfAgnarRequiresGrantedWeapon(t *testing.T) {
	w, m := fangsOfAgnarBuild(t)
	m.Items[0].Raw = "Vampiric Longsword"
	if _, ok := modelResult(t, w, m).Stats["AttackDamagePct"]; ok {
		t.Fatal("Обычный меч той же основы не дарует умение")
	}
}
