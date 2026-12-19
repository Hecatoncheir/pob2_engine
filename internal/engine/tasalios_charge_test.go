package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestTasaliosChargeLanceRequiresRiptide(t *testing.T) {
	w, m := spearfieldBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Seaglass Spear", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSpears/FourSpear10", Weapon: [4]int{50, 50, 1000, 500},
	}})
	const riptide = "Rarity: UNIQUE\nRiptide\nSeaglass Spear"
	m.Items[0].Raw = riptide
	skill := rotationGem("SkillGemTasaliosCharge", 10)
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	m.Config["freezeChance"] = build.ConfigValue{Value: "100"}
	low := modelResult(t, w, m)
	checkValues(t, low, map[string]float64{
		"AttackDamagePct": 148, "AverageDamage": 74, "ColdAverage": 30, "TasalioExplosionDamagePct": 1010,
	})
	if low.Stats["FullDPS"] != 0 || !low.Modifiers.Resolve("CannotFreeze", nil).Known {
		t.Fatal("Показан DPS незавершённой последовательности или выпад может заморозить цель")
	}
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	m.Config["actionTravel"] = build.ConfigValue{Value: "5"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 272, "AverageDamage": 272, "TasalioExplosionDamagePct": 2337, "TasalioBlastRadius": 27,
	})
	m.Groups[0].Gems[0].Level = 10
	m.Groups[0].Gems[0].StatSet = 2
	pull := modelResult(t, w, m)
	if pull.Stats["AttackDamagePct"] > 0 || pull.Stats["AverageDamage"] > 0 {
		t.Fatal("Притяжение ошибочно наносит урон")
	}
	m.Groups[0].Gems[0].StatSet = 3
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Взрыв учитывается без заморозки")
	}
	m.Config["enemyFrozen"] = build.ConfigValue{Value: "true"}
	m.Config["enemyPower"] = build.ConfigValue{Value: "2"}
	blast := modelResult(t, w, m)
	checkValues(t, blast, map[string]float64{
		"AttackDamagePct": 1010, "AverageDamage": 535, "ColdAverage": 428, "SkillRadius": 27,
	})
	if blast.Stats["FullDPS"] != 0 {
		t.Fatal("Один взрыв учтён как повторяемое действие")
	}
	m.Items[0].Raw = "Seaglass Spear"
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Обычное копьё даровало Раж Тасалио")
	}
	m.Items[0].Raw = "Wooden Club"
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Булава даровала Раж Тасалио")
	}
}
