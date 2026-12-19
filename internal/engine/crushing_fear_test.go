package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func crushingFearBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = append(w.Items,
		baseItem{Name: "Wrapped Quarterstaff", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
			ID: "Metadata/Items/Weapons/TwoHandWeapons/Staves/FourQuarterstaff1", Weapon: [4]int{10, 20, 800, 500},
		}},
		baseItem{Name: "Engraved Bracers", Slots: []string{"Gloves"}, Item: clientmeta.Item{
			ID: "Metadata/Items/Armours/Gloves/FourGlovesDex8",
		}},
	)
	g := rotationGem("SkillGemCrushingFear", 10)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Items[0].Raw = "Wrapped Quarterstaff"
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Rarity: UNIQUE\nHorror's Flight\nEngraved Bracers"})
	m.Slots["Gloves"] = 3
	m.Level = 90
	m.Config = map[string]build.ConfigValue{
		"critChance": {Value: "0"}, "useEnemyArmour": {Value: "false"}, "rotationSeconds": {Value: "1.5"},
	}
	return w, m
}

func TestCrushingFearPrimaryStrike(t *testing.T) {
	w, m := crushingFearBuild(t)
	// По 50% каждого типа, округлённые диапазоны 11–21 и 17–34.
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 211, "ConversionPct": 50, "HitChance": 100,
		"Group1Strikes": 1, "FullDPS": 32 / 1.5,
	})
	m.Groups[0].Gems[0].Level = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 343, "Group1Strikes": 1, "FullDPS": 51 / 1.5})
}

func TestCrushingFearCullWave(t *testing.T) {
	w, m := crushingFearBuild(t)
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "1"}
	m.Config["enemyPower"] = build.ConfigValue{Value: "5"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"NearbyTargetDPS": 0, "FullDPS": 32 / 1.5})
	m.Config["enemyLifePct"] = build.ConfigValue{Value: "5"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"Group1Culls": 1, "Group1Followups": 1, "CrushingFearWaveRadius": 3 * math.Sqrt(1.25),
		"NearbyTargetDPS": 15 * 7.9 * 1.5 / 1.5, "FullDPS": 32 / 1.5,
	})
}

func TestCrushingFearRequiresStaffAndGloves(t *testing.T) {
	w, m := crushingFearBuild(t)
	delete(m.Slots, "Gloves")
	r := modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 {
		t.Fatal("Умение без перчаток не должно действовать")
	}
	m.Slots["Gloves"] = 3
	m.Items[0].Raw = "Wooden Club"
	r = modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 {
		t.Fatal("Для умения требуется боевой посох")
	}
}
