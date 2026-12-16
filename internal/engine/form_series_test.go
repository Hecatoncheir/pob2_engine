package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func formBuild(t *testing.T, name string, level, quality int) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	m.Level = 90
	w.Items = append(w.Items, baseItem{Name: "Changeling Talisman", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/Talismans/Talisman1", Weapon: [4]int{8, 13, 800, 800},
	}})
	m.Items[0].Raw = "Changeling Talisman"
	g := rotationGem("SkillGem"+name, level)
	if len(clientmeta.Actions(g.ID)) == 0 {
		g.ID = "Metadata/Items/Gem/SkillGem" + name
	}
	g.Quality = quality
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	return w, m
}

type formSample struct {
	Name                  string
	Quality, WeaponMillis int
	Settings              map[string]string
	Expected              map[string]float64
}

func TestFormSeries(t *testing.T) {
	var ref struct {
		Client, Tree, Formula string
		Level                 int
		Conditions            map[string]string
		Cases                 []formSample
	}
	raw, err := os.ReadFile("../../testdata/native/forms.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	v := LeagueVersion()
	if v.Client != ref.Client || v.Tree != ref.Tree || formulaVersion != ref.Formula {
		t.Fatal(v)
	}
	for _, sample := range ref.Cases {
		t.Run(sample.Name, func(t *testing.T) {
			checkForm(t, sample, ref.Level, ref.Conditions)
		})
	}
}

func checkForm(t *testing.T, sample formSample, level int, conditions map[string]string) {
	t.Helper()
	w, m := formBuild(t, sample.Name, level, sample.Quality)
	if sample.WeaponMillis > 0 {
		w.Items[1].Weapon[2] = sample.WeaponMillis
	}
	for _, opts := range []map[string]string{conditions, sample.Settings} {
		for k, v := range opts {
			m.Config[k] = build.ConfigValue{Value: v}
		}
	}
	r := modelResult(t, w, m)
	checkValues(t, r, sample.Expected)
	if r.Stats["FullDPS"] <= 0 {
		t.Fatal(r.Issues)
	}
	m.Items[0].Raw = "Wooden Club"
	if r := modelResult(t, w, m); r.Stats["FullDPS"] != 0 || len(r.Issues) == 0 {
		t.Fatal("Неверное оружие должно исключить атаку и объяснить причину")
	}
}
