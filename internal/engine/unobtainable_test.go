package engine

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

const oldBleed = "Metadata/Items/Gems/SupportGemLacerateThree"

func TestUnobtainableSupports(t *testing.T) {
	w, m := maceBuild(t)
	base := modelResult(t, w, m)
	for _, suffix := range []string{"Lacerate", "LacerateTwo", "LacerateThree", "LacerateFour", "Envenom", "EnvenomTwo", "EnvenomThree", "PinpointCritical", "MartialTempoThree"} {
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
			if !hasUnavailableIssue(result, id) {
				t.Fatal("Не указана причина пропуска")
			}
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

func hasUnavailableIssue(r calculation.Result, id string) bool {
	for _, issue := range r.Issues {
		if issue.Code == "unavailable" && strings.Contains(issue.Message, id) {
			return true
		}
	}
	return false
}

func TestRefutationUnavailable(t *testing.T) {
	w, m := supportModel(t)
	const id = "Metadata/Items/Gems/SkillGemRefutation"
	w.Gems = []gem{{ID: id, Name: "Refutation", Levels: []int{1}}, {ID: rapidID, Support: true, Levels: []int{1}}}
	gems := m.Groups[0].Gems
	gems[0].ID = id
	if len(w.gemEntries("skills")) != 0 || len(w.matchingSupports(gems, nil)) != 0 {
		t.Fatal("Недоступное умение участвует в подборе")
	}
	r := modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 || !hasUnavailableIssue(r, id) || !gems[0].Enabled {
		t.Fatal("Недоступное умение учтено, пропущено без сообщения или изменено в документе")
	}
}

func TestPreferCurrentElementalPenetration(t *testing.T) {
	const prefix = "Metadata/Items/Gems/SupportGem"
	const id = prefix + "ElementalPenetration"
	w := newSession(t)
	for _, suffix := range []string{"ColdPenetration", "ElementalPenetration", "FirePenetration", "LightningPenetration"} {
		w.Gems = append(w.Gems, gem{ID: prefix + suffix, Name: "Elemental Penetration", RU: "Пронизывающие стихии", Support: true, Levels: []int{1}})
	}
	for _, name := range []string{"Elemental Penetration", "Пронизывающие стихии", id} {
		got, err := w.characterGem(characterItem{TypeLine: name})
		if err != nil || got.ID != id {
			t.Fatalf("Импорт %q вернул %q, %v", name, got.ID, err)
		}
	}
	if _, err := w.characterGem(characterItem{TypeLine: prefix + "FirePenetration"}); err == nil || !strings.Contains(err.Error(), "Пронизывающие стихии") {
		t.Fatal("При импорте старого идентификатора не предложена замена")
	}
	catalog := gamedata.RuntimeCatalog{TreeVersion: "1.0.0", Classes: []gamedata.Class{{ID: 1}}, Nodes: []gamedata.Node{{ID: 1}}}
	w.addClientData(&catalog)
	data, err := gamedata.NewRuntimeCatalog(catalog, "test", "test", "")
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := (build.AddSupportEdit{SupportID: "Elemental Penetration"}).Resolve(data)
	if err != nil || got.ID != id {
		t.Fatal("По имени должна выбираться действующая поддержка", err)
	}
}
