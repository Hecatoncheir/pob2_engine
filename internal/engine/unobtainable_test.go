package engine

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

const oldBleed = "Metadata/Items/Gems/SupportGemLacerateThree"

func TestUnobtainableSupports(t *testing.T) {
	w, m := maceBuild(t)
	base := modelResult(t, w, m)
	for _, suffix := range []string{"Lacerate", "LacerateTwo", "LacerateThree", "LacerateFour", "Envenom", "EnvenomTwo", "EnvenomThree"} {
		t.Run(suffix, func(t *testing.T) {
			id := "Metadata/Items/Gems/SupportGem" + suffix
			w.Gems = []gem{{ID: earthshatterID, Levels: []int{10}}, {ID: id, Support: true, Levels: []int{1}, Name: "Other locale"}}
			w.unavailable = unavailableGems(w.Gems)
			if len(w.gemEntries("supports")) != 0 || len(w.gemEntries("gems")) != 1 {
				t.Fatal("Недоступная поддержка появилась в каталоге")
			}
			gems := m.Groups[0].Gems
			assertUnavailableCandidate(t, w, gems, id)
			group := slices.Clone(m.Groups)
			group[0].Gems = append(slices.Clone(gems), build.Gem{ID: id, Level: 1, Enabled: true})
			input := m
			input.Groups = group
			result := modelResult(t, w, input)
			if !maps.Equal(base.Stats, result.Stats) || !group[0].Gems[1].Enabled {
				t.Fatal("Поддержка изменила расчёт или документ")
			}
			for _, issue := range result.Issues {
				if issue.Code == "unavailable" && strings.Contains(issue.Message, id) {
					return
				}
			}
			t.Fatal("Не указана причина пропуска")
		})
	}
}

func assertUnavailableCandidate(t *testing.T, w *Workbench, gems []build.Gem, id string) {
	t.Helper()
	candidate := w.supportCandidate(gems, id, nil)
	if candidate.Compatible || !strings.Contains(candidate.Reason, "1.0.0") || slices.Contains(w.matchingSupports(gems, nil), id) {
		t.Fatalf("Подбор предлагает %s или не поясняет причину отказа", id)
	}
	if _, err := w.characterGem(characterItem{TypeLine: "Other locale"}); err == nil || !strings.Contains(err.Error(), "нельзя получить") {
		t.Fatal("Импорт персонажа пропустил проверку доступности", err)
	}
}

func TestUnobtainableGroupEdits(t *testing.T) {
	w := newSession(t)
	w.Gems = []gem{{ID: frostboltID, Levels: []int{10}}, {ID: oldBleed, Name: "Bleed III", Support: true, Levels: []int{1}}, {ID: rapidID, Support: true, Levels: []int{1}}}
	catalog := gamedata.RuntimeCatalog{TreeVersion: "1.0.0", Classes: []gamedata.Class{{ID: 1}}, Nodes: []gamedata.Node{{ID: 1}}}
	w.addClientData(&catalog)
	data, err := gamedata.NewRuntimeCatalog(catalog, "test", "test", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{oldBleed, "Bleed III"} {
		if _, _, err := (build.AddSupportEdit{SupportID: id}).Resolve(data); err == nil {
			t.Fatalf("Добавлен %s", id)
		}
	}
	skill := build.GemInput{ID: frostboltID, Level: 10, Enabled: true}
	old := build.GemInput{ID: oldBleed, Level: 1, Enabled: true}
	edit := func(doc *build.Document, gems ...build.GemInput) (*build.Document, error) {
		return doc.Edited(build.Edit{Gems: &build.GemsEdit{GroupID: 1, Enabled: true, Gems: gems}}, data)
	}
	if _, err := edit(w.doc, skill, old); err == nil {
		t.Fatal("Добавлен недоступный камень")
	}
	doc := importedBleed(t, w.doc, skill, data)
	if _, err := edit(doc, skill, old, old); err == nil {
		t.Fatal("Недоступный камень скопирован")
	}
	other := build.GemInput{ID: rapidID, Level: 1, Enabled: true}
	if _, err := edit(doc, skill, old, other); err != nil {
		t.Fatal("Нельзя поправить соседнее гнездо", err)
	}
	if _, err := edit(doc, skill, other); err != nil {
		t.Fatal("Нельзя заменить камень", err)
	}
}

func importedBleed(t *testing.T, doc *build.Document, skill build.GemInput, data *gamedata.Dataset) *build.Document {
	t.Helper()
	base, err := doc.Edited(build.Edit{Gems: &build.GemsEdit{GroupID: 1, Enabled: true, Gems: []build.GemInput{skill}}}, data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base.Export()
	if err != nil {
		t.Fatal(err)
	}
	xml := strings.Replace(string(raw), "</Skill>", `<Gem gemId="`+oldBleed+`"/></Skill>`, 1)
	imported, err := build.Parse([]byte(xml))
	if err != nil {
		t.Fatal(err)
	}
	return imported
}
