package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func cracklingPalmBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Utility Wraps", RU: "Практичные обмотки", Slots: []string{"Gloves"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Armours/Gloves/FourGlovesDexInt6",
	}})
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Rarity: UNIQUE\nThunderfist\nUtility Wraps"})
	delete(m.Slots, "Weapon 1")
	m.Slots["Gloves"] = 3
	hit := rotationGem("SkillGemPlayerDefaultUnarmed", 1)
	hit.ID = "Metadata/Items/Gem/SkillGemPlayerDefaultUnarmed"
	bolt := rotationGem("SkillGemCracklingPalm", 10)
	w.Gems = []gem{{ID: hit.ID}, {ID: bolt.ID}}
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{hit}}, {Enabled: true, Gems: []build.Gem{bolt}}}
	m.MainGroup, m.Level = 2, 90
	m.Config = map[string]build.ConfigValue{
		"rotationSeconds": {Value: "3.2"}, "hitChance": {Value: "100"},
		"critChance": {Value: "0"}, "useEnemyArmour": {Value: "false"}, "shockChance": {Value: "0"},
	}
	return w, m
}

func TestCracklingPalmTriggersOnUnarmedHits(t *testing.T) {
	w, m := cracklingPalmBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 47, "AverageDamage": 54, "Group2Strikes": 5,
		"CracklingPalmLimit": 5, "CracklingPalmWindowSeconds": .5,
		"FullDPS": 92.1875,
	})
	m.Groups[1].Gems[0].Level = 20
	m.Groups[1].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 73, "AverageDamage": 210, "Group2Strikes": 5, "SkillRadius": 16,
		"FullDPS": 335.9375,
	})
}

func TestCracklingPalmLimitsBoltsInRollingWindow(t *testing.T) {
	p := palmTrigger{limit: 5, window: .5}
	for _, step := range []struct {
		at, hits float64
		bolts    int
	}{{0, 7, 5}, {.49, 3, 0}, {.5, 2, 2}, {.5, .4, 0}, {.6, .6, 1}} {
		if got := p.admit(step.at, step.hits); got != step.bolts {
			t.Errorf("Время %g с, разрядов %d, ожидалось %d", step.at, got, step.bolts)
		}
	}
}

func TestCracklingPalmNeedsGlovesAndUnarmedHit(t *testing.T) {
	w, m := cracklingPalmBuild(t)
	m.Groups[0].Gems[0].Enabled = false
	r := modelResult(t, w, m)
	if r.Stats["Group2Strikes"] > 0 {
		t.Fatal("Постоянное умение не создаёт разряд само по себе")
	}
	m.Groups[0].Gems[0].Enabled = true
	m.Slots["Weapon 1"] = 1
	r = modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Атака с оружием не запускает разряд")
	}
	delete(m.Slots, "Weapon 1")
	m.Items[2].Raw = "Rarity: RARE\nThunderfist\nUtility Wraps"
	r = modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Одноимённые редкие перчатки не даруют умение")
	}
}
