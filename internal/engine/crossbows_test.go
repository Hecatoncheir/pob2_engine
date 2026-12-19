package engine

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const explosiveID = "Metadata/Items/Gem/SkillGemExplosiveShot"
const glacialID = "Metadata/Items/Gem/SkillGemGlacialBolt"
const crossbowBase = "Metadata/Items/Weapons/TwoHandWeapons/Crossbows/FourCrossbow"

func boltGroup(id string) build.Group {
	return build.Group{Enabled: true, Gems: []build.Gem{{ID: id, Level: 15, Enabled: true, Quality: 15}}}
}

func boltBuild(t *testing.T) (*Workbench, build.Model, map[string]float64) {
	t.Helper()
	var ref struct {
		Client, Tree, Formula string
		Conditions            map[string]string
		Shot                  map[string]float64
	}
	raw, err := os.ReadFile("../../testdata/native/crossbow.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	if v := LeagueVersion(); v.Client != ref.Client || v.Tree != ref.Tree || ref.Formula != formulaVersion {
		t.Fatal(v)
	}
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Makeshift Crossbow", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: crossbowBase + "1", Weapon: [4]int{6, 11, 625, 500}}}, baseItem{Name: "Tense Crossbow", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: crossbowBase + "2", Weapon: [4]int{9, 16, 625, 500}}})
	w.Gems = append(w.Gems, gem{ID: explosiveID}, gem{ID: glacialID})
	m.Items[0].Raw = "Makeshift Crossbow"
	m.Items[1].Raw = "Tense Crossbow"
	m.Level = 90
	m.Groups = []build.Group{boltGroup(explosiveID)}
	m.Config = map[string]build.ConfigValue{}
	for k, v := range ref.Conditions {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	return w, m, ref.Shot
}

func TestBoltCycle(t *testing.T) {
	w, m, expected := boltBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, expected)
	if r.Stats["Group1Unfinished"] != 0 {
		t.Fatal("Пятый выстрел должен завершиться до конца ротации")
	}
	if len(messages(r.Issues)) != 0 {
		t.Fatal(messages(r.Issues))
	}
	m.WeaponSet = 2
	checkValues(t, modelResult(t, w, m), map[string]float64{"WeaponPhysicalMax": 16, "BoltReloadBase": .85, "Speed": 1 / (.625/.7 + .85/.85)})
	m.Groups[0].Gems[0].StatSet = 2
	checkValues(t, modelResult(t, w, m), map[string]float64{"ConversionPct": 80, "AttackDamagePct": 318})
}

func TestBoltChange(t *testing.T) {
	w, m, _ := boltBuild(t)
	m.Groups = []build.Group{boltGroup(glacialID)}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 106, "ConversionPct": 60, "BoltCount": 2, "BaseManaCost": 33, "Group1Uses": 9, "Group1BoltReloads": 5, "Speed": 2 / 2.05, "CycleSeconds": 1.025})
	m.Groups[0].Gems[0].Quality = 9
	checkValues(t, modelResult(t, w, m), map[string]float64{"BoltCount": 1, "Group1Uses": 7})
	m.Groups[0].Gems[0].StatSet = 2
	checkValues(t, modelResult(t, w, m), map[string]float64{"ConversionPct": 100, "AttackDamagePct": 171})
	m.Groups = []build.Group{boltGroup(explosiveID), boltGroup(glacialID)}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 3, "Group2Uses": 3, "Group2BoltReloads": 3, "CycleSeconds": .625 + .8 + .625/.7 + .8/.85})
	if r.Stats["Group1DPS"] <= 0 || r.Stats["Group2DPS"] <= 0 {
		t.Fatal("Нет вклада одной из групп")
	}
}

func TestBoltBoundaries(t *testing.T) {
	w, m, _ := boltBuild(t)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 0, "Group1Uses": 0, "Group1BoltReloads": 1, "RotationManaSpent": 42})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2.1"}
	m.Config["initialMana"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 0, "Group1Uses": 0, "Group1BoltReloads": 1})
	delete(m.Config, "initialMana")
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["FullDPS"]; ok || len(messages(r.Issues)) == 0 {
		t.Fatal("Нельзя стрелять из булавы")
	}
}

func TestRotationUnavailable(t *testing.T) {
	w, m, _ := boltBuild(t)
	for _, groups := range [][]build.Group{nil, {{Enabled: false}}, {{Enabled: true, ExcludeFromDPS: true, Gems: boltGroup(explosiveID).Gems}}} {
		m.Groups = groups
		r := modelResult(t, w, m)
		if _, ok := r.Stats["FullDPS"]; ok || !slices.ContainsFunc(r.Issues, func(i build.Issue) bool { return i.Code == "info" && i.Path == "rotation.unavailable" }) {
			t.Fatal(r.Issues)
		}
	}
}

func TestExplosiveShotReloadQuality(t *testing.T) {
	w, m, _ := boltBuild(t)
	for _, quality := range []int{0, 10, 20} {
		m.Groups[0].Gems[0].Quality = quality
		checkValues(t, modelResult(t, w, m), map[string]float64{
			"BoltReloadModifier": float64(quality - 30),
			"BoltReloadSeconds":  .8 / (.7 + float64(quality)/100),
			"BoltFiringRate":     1.12,
		})
	}
}
