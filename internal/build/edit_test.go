package build

import (
	"bytes"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata/files"
)

func TestLegacyMainSkillIndexFollowsGroupEdits(t *testing.T) {
	data, err := gamedata.Load(files.Fixture)
	if err != nil {
		t.Fatal(err)
	}
	xml, err := os.ReadFile("../../testdata/reference/0.0.5/caster-main.xml")
	if err != nil {
		t.Fatal(err)
	}
	xml = bytes.Replace(xml, []byte(`mainSocketGroup="2"`), []byte(`mainSocketGroup="1"`), 1)
	doc, err := Parse(xml)
	if err != nil {
		t.Fatal(err)
	}
	assertMainGroup(t, doc, 2)
	selected, err := doc.Edited(Edit{Selection: &SelectionEdit{MainGroup: 3}}, data)
	if err != nil {
		t.Fatal(err)
	}
	assertMainGroup(t, selected, 3)
	deleted, err := selected.Edited(Edit{Gems: &GemsEdit{GroupID: 1, Delete: true}}, data)
	if err != nil {
		t.Fatal(err)
	}
	assertMainGroup(t, deleted, 2)
	assertMainGroup(t, doc, 2)
}

func assertMainGroup(t *testing.T, doc *Document, id int) {
	t.Helper()
	model, err := doc.Model()
	if err != nil || model.MainGroup != id {
		t.Fatalf("основная группа %d, ожидалась %d: %v", model.MainGroup, id, err)
	}
}

func TestEditsPreserveOriginalAndUnknownContent(t *testing.T) {
	xml := bytes.Replace(fixture(t), []byte(`</PathOfBuilding2>`), []byte(`<Future value="kept"/></PathOfBuilding2>`), 1)
	doc, err := Parse(xml)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := doc.Export()
	data, err := gamedata.Load(files.Fixture)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := doc.Edited(Edit{Config: &ConfigEdit{Name: "enemyFireResist", Value: &ConfigValue{Type: "number", Value: "25"}}}, data)
	if err != nil {
		t.Fatal(err)
	}
	model, _ := changed.Model()
	if model.Config["enemyFireResist"].Value != "25" {
		t.Fatal("условие не изменено")
	}
	after, _ := changed.Export()
	if !bytes.Contains(after, []byte(`<Future value="kept"></Future>`)) {
		t.Fatal("потеряно неизвестное содержимое")
	}
	original, _ := doc.Export()
	if !bytes.Equal(before, original) {
		t.Fatal("изменён исходный документ")
	}
	_, err = doc.Edited(Edit{Config: &ConfigEdit{Name: "bad", Value: &ConfigValue{Type: "boolean", Value: "not-bool"}}}, data)
	if err == nil {
		t.Fatal("неверная правка принята")
	}
	original, _ = doc.Export()
	if !bytes.Equal(before, original) {
		t.Fatal("ошибка оставила частичную правку")
	}
}

func TestAddSupportPreservesImportedGroup(t *testing.T) {
	data, err := gamedata.Load(files.Fixture)
	if err != nil {
		t.Fatal(err)
	}
	input, err := os.ReadFile("../../testdata/reference/0.0.5/caster-main.xml")
	if err != nil {
		t.Fatal(err)
	}
	input = bytes.Replace(input, []byte(`label="Lightning" enabled="true" includeInFullDPS="true"`),
		[]byte(`label="Lightning" enabled="true" includeInFullDPS="false" future="kept"`), 1)
	doc, err := Parse(input)
	if err != nil {
		t.Fatal(err)
	}
	added, err := doc.Edited(Edit{AddSupport: &AddSupportEdit{SupportID: "SupportRapidCastingPlayer"}}, data)
	if err != nil {
		t.Fatal(err)
	}
	checkOnlySupportAppended(t, doc, added)
}

func checkOnlySupportAppended(t *testing.T, before, after *Document) {
	t.Helper()
	set, err := after.active("Skills", "SkillSet", "activeSkillSet")
	if err != nil {
		t.Fatal(err)
	}
	group := set.children("Skill")[1]
	gems := group.children("Gem")
	last := gems[len(gems)-1]
	if last.attr("skillId", "") != "SupportRapidCastingPlayer" || last.attr("enabled", "") != "true" {
		t.Fatal("в выбранной группе нет включённой поддержки")
	}
	group.remove(last)
	before.clearCachedResults()
	want, err := before.Export()
	if err != nil {
		t.Fatal(err)
	}
	got, err := after.Export()
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("изменился другой участок импортированного XML: %v", err)
	}
}

func TestGemsEquipmentPassivesAndSelection(t *testing.T) {
	doc, err := Parse(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	data, err := gamedata.Load(files.Fixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []Edit{
		{Level: &LevelEdit{Level: 90}},
		{Gems: &GemsEdit{GroupID: 1, Enabled: true, Gems: []GemInput{{ID: "FireballPlayer", Level: 15, Enabled: true}, {ID: "SupportRapidCastingPlayer", Level: 1, Enabled: true}}}},
		{Equipment: &EquipmentEdit{Slot: "Ring 1", Raw: "Rarity: Normal\nLazuli Ring\nImplicits: 1\n+25 to maximum Mana"}},
		{Passives: &PassivesEdit{Nodes: []int{4739, 18845}}},
		{Selection: &SelectionEdit{WeaponSet: 2, MainGroup: 1}},
	} {
		doc, err = doc.Edited(edit, data)
		if err != nil {
			t.Fatal(err)
		}
	}
	m, err := doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	if m.Level != 90 || m.WeaponSet != 2 || m.Slots["Ring 1"] != 1 || len(m.Items) != 1 || len(m.Nodes) != 3 || len(m.Groups[0].Gems) != 2 {
		t.Fatalf("неверная модель: %+v", m)
	}
	xml, err := doc.Export()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(xml, []byte(`<PlayerStat`)) {
		t.Fatal("не очищен старый числовой кэш")
	}
	if _, err = Parse(xml); err != nil {
		t.Fatal(err)
	}
}

func TestStatSetIndexForGrantedEffect(t *testing.T) {
	gem := newElement("Gem")
	gem.set("gemId", "attack")
	gem.set("statSetIndex", "1")
	if err := applyGemChoice(gem, SkillChoiceEdit{OptionID: 2}, SkillChoiceChange{Effect: "attack"}); err != nil {
		t.Fatal(err)
	}
	gem.set("statSetIndex", "1")
	got, err := readGem(gem)
	if err != nil || got.StatSet != 2 {
		t.Fatal(got, err)
	}
	var m Model
	inspectExtensions(gem, "/Gem", &m, true)
	if len(m.Issues) > 0 {
		t.Fatal(m.Issues)
	}
	gem.children("StatSetIndex")[0].set("index", "-2")
	if _, err := readGem(gem); err == nil {
		t.Fatal("Допущен неверный индекс части")
	}
}

func TestPreserveGemSockets(t *testing.T) {
	group := newElement("Skill")
	current := newElement("Gem")
	current.set("gemId", "fire")
	current.set("statSetIndex", "2")
	current.set("pob2SupportSocketCount", "1")
	group.set("minionCount", "2")
	group.parts = append(group.parts, part{element: current})
	edited := newElement("Gem")
	edited.set("gemId", "fire")
	nodes := []*element{edited, newElement("Gem")}
	if err := preserveSkillOptions(group, nodes, nil); err != nil || edited.attr("pob2SupportSocketCount", "") != "1" || edited.attr("statSetIndex", "") != "2" {
		t.Fatal(err)
	}
	if err := preserveSkillOptions(group, append(nodes, newElement("Gem")), nil); err == nil {
		t.Fatal("Принята лишняя поддержка")
	}
	replacement := newElement("Gem")
	replacement.set("gemId", "cold")
	if err := preserveSkillOptions(group, []*element{replacement}, nil); err != nil || replacement.attr("pob2SupportSocketCount", "") != "" || group.attr("minionCount", "") != "0" {
		t.Fatal("Настройки перенесены другому умению")
	}
}

func TestSetSelections(t *testing.T) {
	doc, err := Parse([]byte(`<PathOfBuilding2><Build className="Sorceress" level="85"/><Items weaponSet="1"><ItemSet id="1" weaponSet="2"/><ItemSet id="2" weaponSet="1"/></Items><Skills><SkillSet id="1" mainSocketGroup="2"/><SkillSet id="2" mainSocketGroup="1"/></Skills></PathOfBuilding2>`))
	if err != nil {
		t.Fatal(err)
	}
	check := func(id int) {
		t.Helper()
		m, err := doc.Model()
		if err != nil || m.WeaponSet != id || m.MainGroup != id {
			t.Fatalf("Оружие %d и группа %d, ожидалось %d, ошибка %v", m.WeaponSet, m.MainGroup, id, err)
		}
	}
	check(2)
	if err = doc.editSelection(SelectionEdit{WeaponSet: 1, MainGroup: 1}); err != nil {
		t.Fatal(err)
	}
	check(1)
	if err = doc.editSelection(SelectionEdit{Sets: &ActiveSets{Items: 2, Skills: 2}, MainGroup: 2, WeaponSet: 2}); err != nil {
		t.Fatal(err)
	}
	check(2)
	if err = doc.editSelection(SelectionEdit{Sets: &ActiveSets{Items: 1, Skills: 1}}); err != nil {
		t.Fatal(err)
	}
	check(1)
}

func TestWeaponSelectionPrecedence(t *testing.T) {
	for _, tc := range []struct {
		local string
		want  int
	}{
		{`weaponSet="1" useSecondWeaponSet="true" useThirdWeaponSet="false"`, 2},
		{`weaponSet="2" useSecondWeaponSet="false"`, 1},
		{`weaponSet="1"`, 1},
		{"", 2},
	} {
		doc, err := Parse([]byte(`<PathOfBuilding2><Build className="Sorceress" level="85"/><Items weaponSet="2"><ItemSet id="1" ` + tc.local + `/></Items></PathOfBuilding2>`))
		if err != nil {
			t.Fatal(err)
		}
		m, err := doc.Model()
		if err != nil || m.WeaponSet != tc.want {
			t.Errorf("%s, выбран %d, ожидался %d, ошибка %v", tc.local, m.WeaponSet, tc.want, err)
		}
	}
}
