package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func geminiBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m, _ := boltBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Dyad Crossbow", RU: "Парный самострел", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: crossbowBase + "5", Weapon: [4]int{100, 100, 625, 500},
	}})
	m.Items[0].Raw = "Rarity: UNIQUE\nDouble Vision\nDyad Crossbow\n--------\nGrants Skill: Level 20 Gemini Surge\nWhen you Reload, triggers Gemini Surge to alternately\ngain 2 Cold Surges or 3 Fire Surges"
	m.Groups[0].Gems[0].Quality = 0
	m.Config = map[string]build.ConfigValue{
		"rotationSeconds": {Value: "6"}, "hitChance": {Value: "100"},
		"critChance": {Value: "0"}, "useEnemyArmour": {Value: "false"}, "surgeHits": {Value: "5"},
	}
	return w, m
}

func TestGeminiSurgeAlternatesOnReload(t *testing.T) {
	w, m := geminiBuild(t)
	r := modelResult(t, w, m)
	s := r.Stats
	checkValues(t, r, map[string]float64{
		"GeminiSurgeGrantedLevel": 20, "GeminiSurgeLimit": 10, "GeminiSurgeAttackDamagePct": 217,
		"GeminiColdSurgesPerReload": 2, "GeminiFireSurgesPerReload": 3,
		"GeminiSurgeProjectileLimit": 1,
	})
	if s["GeminiColdSurgesGained"] < 2 || s["GeminiFireSurgesGained"] < 3 {
		t.Errorf("Перезарядки должны выдавать попеременно холод и огонь: %v / %v", s["GeminiColdSurgesGained"], s["GeminiFireSurgesGained"])
	}
	uses := s["GeminiColdSurgesUsed"] + s["GeminiFireSurgesUsed"]
	if uses == 0 {
		t.Fatal("Заряженные болты должны расходовать всплески")
	}
	checkValues(t, r, map[string]float64{
		"GeminiSurgeBlastsAtTarget": 3, "GeminiSurgeDPS": 108.5,
	})
}

func TestGeminiSurgeNeedsUniqueAndCompletedReload(t *testing.T) {
	w, m := geminiBuild(t)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	m.Config["customMods"] = build.ConfigValue{Value: "60% reduced Attack Speed"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"GeminiColdSurgesGained": 0, "GeminiFireSurgesGained": 0})
	m.Items[0].Raw = "Rarity: RARE\nDouble Vision\nDyad Crossbow\n--------\nGrants Skill: Level 20 Gemini Surge"
	if _, ok := modelResult(t, w, m).Stats["GeminiSurgeGrantedLevel"]; ok {
		t.Fatal("Редкий предмет не выдаёт всплеск")
	}
}
