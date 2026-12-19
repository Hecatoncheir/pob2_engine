package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func chaosSurgeBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := spearfieldBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Helix Spear", RU: "Спиралевидное копьё", Slots: []string{"Weapon 1", "Weapon 2"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSpears/FourSpear13", Weapon: [4]int{100, 100, 625, 500},
	}})
	g := rotationGem("SkillGemLightningSpear", 1)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Items[0].Raw = "Rarity: UNIQUE\nSpire of Ire\nHelix Spear\n--------\nGrants Skill: Level 20 Chaotic Surge"
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "4"}
	m.Config["frenzyCharges"] = build.ConfigValue{Value: "1"}
	m.Config["surgeHits"] = build.ConfigValue{Value: "1"}
	return w, m
}

func TestChaosSurgeFromActiveUnique(t *testing.T) {
	w, m := chaosSurgeBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"ChaosSurgeAttackDamagePct": 217, "ChaosSurgesGained": 2, "ChaosSurgesUsed": 2, "ChaosSurgeDPS": 108.5,
	})
	m.Items[0].Raw = "Редкость: Уникальный\nВиток гнева\nСпиралевидное копьё\n--------\nДарует умение: Всплеск хаоса 16-го уровня"
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"ChaosSurgeGrantedLevel": 16, "ChaosSurgesGained": 2, "ChaosSurgesUsed": 2,
	})
}

func TestChaosSurgeRequiresUniqueAndProjectile(t *testing.T) {
	w, m := chaosSurgeBuild(t)
	m.Items[0].Raw = "Rarity: RARE\nSpire of Ire\nHelix Spear\n--------\nGrants Skill: Level 20 Chaotic Surge"
	if _, ok := modelResult(t, w, m).Stats["ChaosSurgesGained"]; ok {
		t.Fatal("Одноимённое редкое копьё не выдаёт всплеск")
	}
	w, m = chaosSurgeBuild(t)
	g := rotationGem("SkillGemSpearfield", 1)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config["frenzySpendRate"] = build.ConfigValue{Value: "1"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"ChaosSurgesGained": 2, "ChaosSurgesUsed": 0, "ChaosSurgeDPS": 0})
}
