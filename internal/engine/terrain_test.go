package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

type terrainExample struct {
	Name, Weapon, Support string
	Unavailable           bool
	Skills                []string
	Config                map[string]string
	Stats                 map[string]float64
}

func (item terrainExample) run(t *testing.T, level int) calculation.Result {
	t.Helper()
	w, m := maceBuild(t)
	m.Level = 90
	switch item.Weapon {
	case "sword":
		w, m = perforateModel(t)
	case "dagger":
		w.Items[0] = baseItem{Name: "Honed Dagger", Slots: []string{"Weapon 1", "Weapon 2"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/Daggers/FourDagger3Endgame", Weapon: [4]int{10, 10, 1000, 1500}}}
	case "spear":
		w.Items[0] = baseItem{Name: "Hardwood Spear", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSpears/FourSpear1", Weapon: [4]int{5, 9, 625, 500}}}
	case "bow":
		w.Items[0] = baseItem{Name: "Crude Bow", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/Bows/FourBow1", Weapon: [4]int{6, 9, 833, 500}}}
	case "staff":
		w.Items[0] = baseItem{Name: "Wrapped Quarterstaff", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/Staves/FourQuarterstaff1", Weapon: [4]int{7, 12, 714, 1000}}}
	case "mace":
	default:
		t.Fatal("Неизвестный тип оружия", item.Weapon)
	}
	m.Items[0].Raw = w.Items[0].Name
	m.Level = 90
	m.Groups = nil
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "10"}, "hitChance": {Value: "100"}}
	for _, name := range item.Skills {
		id := "Metadata/Items/" + name
		s := build.Gem{ID: id, Level: level, Enabled: true}
		data := gem{ID: id}
		if name == "Gems/SkillGemIceNova" {
			data.Damage = map[int][]any{10: {"cold", 34., 51.}}
		}
		if name == "Gems/SkillGemFrostWall" {
			data.Damage = map[int][]any{10: {"cold", 50., 76.}}
		}
		if name == "Gem/SkillGemFireball" {
			data.Damage = map[int][]any{10: {"fire", 66., 99.}}
		}
		w.Gems = append(w.Gems, data)
		m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{s}})
	}
	if item.Support != "" {
		id := "Metadata/Items/" + item.Support
		w.Gems = append(w.Gems, gem{ID: id, Support: true})
		m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: id, Level: 1, Enabled: true})
	}
	for key, value := range item.Config {
		m.Config[key] = build.ConfigValue{Value: value}
	}
	return modelResult(t, w, m)
}

func (item terrainExample) check(t *testing.T, r calculation.Result) {
	t.Helper()
	if !item.Unavailable {
		checkValues(t, r, item.Stats)
		return
	}
	if !hasUnavailableIssue(r, item.Support) {
		t.Fatal("Не указана недоступная поддержка")
	}
	for key, expected := range item.Stats {
		if r.Stats[key] != expected {
			t.Errorf("%s = %v, ожидалось %v", key, r.Stats[key], expected)
		}
	}
}

func TestTerrainActions(t *testing.T) {
	var ref struct {
		Client, Tree, Formula string
		Level                 int
		Cases                 []terrainExample
	}
	raw, err := os.ReadFile("../../testdata/native/terrain.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	v := LeagueVersion()
	if v.Client != ref.Client || v.Tree != ref.Tree || formulaVersion != ref.Formula {
		t.Fatal("Условия проверки требуют пересмотра", v)
	}
	for _, item := range ref.Cases {
		t.Run(item.Name, func(t *testing.T) {
			r := item.run(t, ref.Level)
			requireNoGemLimit(t, r)
			item.check(t, r)
			if r.Stats["FullDPS"] > 0 {
				assertDamageBins(t, r.CombatLog)
			}
		})
	}
}

func TestBladeFont(t *testing.T) {
	item := terrainExample{Skills: []string{"Gems/SkillGemEarthrend"}, Weapon: "sword", Support: "Gems/SupportGemGalvanisingBladesTwo"}
	near := item.run(t, 10)
	item.Config = map[string]string{"buriedBladeDistance": "2.01"}
	far := item.run(t, 10)
	item.Support = ""
	base := item.run(t, 10)
	checkValues(t, far, map[string]float64{"FullDPS": base.Stats["FullDPS"]})
	if near.Stats["FullDPS"] <= far.Stats["FullDPS"] {
		t.Fatal("Бонус в пределах двух метров отсутствует")
	}
	v := &bladeSource{bonus: 4, limit: 10, duration: 8, inReach: true}
	var b bladeField
	for range 12 {
		b.plant(v, 0, 0)
	}
	if len(b.active) != 10 || b.aura(v, 7.99) != 20 || b.aura(v, 8) != 0 {
		t.Fatal("Предел клинков или срок их действия")
	}
}
