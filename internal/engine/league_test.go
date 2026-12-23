package engine

import (
	"encoding/json"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
)

func leagueTest(t *testing.T) (*Calculator, Baseline) {
	t.Helper()
	c := newSession(t).Calculator
	c.Gems = []gem{{ID: frostboltID, Name: "Frostbolt", Levels: []int{1}, Damage: map[int][]any{1: {"cold", 5., 8.}}}}
	c.Items = []baseItem{{Item: clientmeta.Item{ID: "test"}, Name: "Lazuli Ring", Slots: []string{"Ring 1"}}}
	xml, err := os.ReadFile("../../testdata/native/sessions/frostbolt.xml")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := c.LeagueSnapshot(t.Context(), xml)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ReadLeagueSnapshot(data)
	if err != nil {
		t.Fatal(err)
	}
	return c, b
}

func TestLeagueSnapshotAndCopy(t *testing.T) {
	c, b := leagueTest(t)
	r, err := c.CompareLeague(t.Context(), b, nil)
	if err != nil || r.Preview == "" || len(r.Copy) == 0 || !maps.Equal(r.After, r.Before) || len(r.Affected) != 0 {
		t.Fatal(err, r.Conflicts, r.Affected)
	}
	for _, d := range r.Changes {
		if len(d.Entries) > 0 {
			t.Fatal("ложные изменения", d.Entries[0])
		}
	}
	c.Gems[0].Damage[1] = []any{"cold", 8., 10.}
	changed, err := c.CompareLeague(t.Context(), b, nil)
	if err != nil || changed.After["HitDPS"] <= r.After["HitDPS"] || len(changed.Affected) != 1 || changed.Preview == r.Preview {
		t.Fatal(err, changed.Affected)
	}
	if _, err = c.CompareLeague(t.Context(), b, []byte(b.XML)); err == nil {
		t.Fatal("нельзя брать показатели из другой сборки")
	}
	data, _ := json.Marshal(Snapshot{Schema: 1, Digest: "broken", Baseline: b})
	if _, err = ReadLeagueSnapshot(data); err == nil {
		t.Fatal("пропущена подмена данных")
	}
}

func TestLeagueBlocksAmbiguousChanges(t *testing.T) {
	c, b := leagueTest(t)
	key, _ := b.Catalog.Positions()
	n := b.Catalog.Nodes[key[54447]]
	delete(b.Catalog.Nodes, key[54447])
	b.Catalog.Nodes["other"] = n
	c.Gems[0].Levels = []int{2}
	r, err := c.CompareLeague(t.Context(), b, nil)
	if err != nil || len(r.Conflicts) != 2 || r.Preview != "" || r.Copy != nil {
		t.Fatal(err, r.Conflicts)
	}
	b.Catalog.Nodes["duplicate"] = n
	if _, err = c.CompareLeague(t.Context(), b, nil); err == nil {
		t.Fatal("принята неоднозначная позиция")
	}
}

func TestLeagueArchivesAndRechecksPaths(t *testing.T) {
	c, _ := leagueTest(t)
	b, err := PreviousTree()
	if err != nil {
		t.Fatal(err)
	}
	xml := `<PathOfBuilding2><Build level="15" className="Warrior"/><Tree><Spec classId="6" treeVersion="0.5.5" nodes="47175,3936"/></Tree><Skills><SkillSet id="1"/></Skills><Items><ItemSet id="1"/></Items><Config><ConfigSet id="1"/></Config></PathOfBuilding2>`
	doc, err := build.Parse([]byte(xml))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Calculate(t.Context(), doc); err == nil {
		t.Fatal("старые номера нельзя рассчитывать на новом дереве")
	}
	xml = strings.Replace(xml, "0.5.5", "1.0.0", 1)
	r, err := c.CompareLeague(t.Context(), b, []byte(xml))
	if err != nil || len(r.Copy) == 0 || r.Changes["nodes"].Added == 0 || len(r.Warnings) == 0 {
		t.Fatal(err, r.Conflicts)
	}
	if _, ok := r.Changes["gems"]; ok {
		t.Fatal("у старого дерева нет таблицы камней")
	}
	ids, _ := b.Catalog.Positions()
	id := ids[3936]
	entry := b.Catalog.Nodes[id]
	entry.Index = 99999
	b.Catalog.Nodes[id] = entry
	moved, err := c.CompareLeague(t.Context(), b, []byte(strings.Replace(xml, ",3936", ",99999", 1)))
	if err != nil || !strings.Contains(string(moved.Copy), "3936") {
		t.Fatal(err, moved.Conflicts)
	}
	broken, err := c.CompareLeague(t.Context(), b, []byte(strings.Replace(xml, ",3936", ",46325", 1)))
	if err != nil || len(broken.Conflicts) == 0 || len(broken.Copy) != 0 {
		t.Fatal(err, broken.Conflicts)
	}
}

func TestRejectStaleFormulas(t *testing.T) {
	c, b := leagueTest(t)
	data := strings.Replace(b.XML, "<Build ", `<Build dataRevision="other" `, 1)
	doc, err := build.Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Calculate(t.Context(), doc); err == nil {
		t.Fatal("несовместимые правила приняты")
	}
	b.Catalog.Rules["formulas"] = league.Entry{Name: "Формулы", Effects: "changed"}
	r, err := c.CompareLeague(t.Context(), b, nil)
	if err != nil || r.Changes["rules"].Changed != 1 || len(r.Affected) != 1 {
		t.Fatal(err, r.Affected)
	}
}

func TestRejectUnsupportedGemFormat(t *testing.T) {
	_, b := leagueTest(t)
	gem := b.Catalog.Gems[frostboltID]
	for _, format := range []int{0, 1, 3} {
		gem.Format = format
		b.Catalog.Gems[frostboltID] = gem
		raw, err := json.Marshal(Snapshot{Schema: 1, Digest: league.Hash(b), Baseline: b})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = ReadLeagueSnapshot(raw); err == nil || !strings.Contains(err.Error(), "формат камней") {
			t.Fatalf("формат %d, ошибка %v", format, err)
		}
	}
}

func TestLeagueDoesNotGuessActionFromGemID(t *testing.T) {
	_, b := leagueTest(t)
	id := "Metadata/Items/Gems/SkillGemLightningArrow"
	old := league.Entry{Format: gemFormat, Name: "Lightning Arrow", Kind: "skill", Levels: []int{1}, Parts: map[int]string{1: id}}
	next := old
	next.Parts = map[int]string{1: "LightningArrowPlayer"}
	b.Catalog.Gems[id] = old
	report := LeagueReport{From: LeagueVersion(), To: LeagueVersion()}
	m := migration{LeagueReport: &report, old: b, current: league.Catalog{Gems: league.Entries{id: next}}, edit: build.LeagueEdit{Names: map[string]string{}}}
	m.gem(build.Gem{ID: id, Level: 1, StatSet: 1})
	if len(report.Conflicts) != 1 || len(m.edit.Names) != 0 {
		t.Fatal("подмена действия", report.Conflicts)
	}
}
