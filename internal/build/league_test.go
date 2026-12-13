package build

import (
	"strings"
	"testing"
)

func TestLeagueMovesAllNodeReferencesOnCopy(t *testing.T) {
	const input = `<PathOfBuilding2><Build className="Witch" level="40"><PlayerStat stat="Life" value="123"/></Build>
<Tree><Spec classId="1" treeVersion="0.5.5" nodes="10,20,30,40">
<WeaponSet1 nodes="20"/><WeaponSet2 nodes="30"/>
<Overrides><AttributeOverride intNodes="20" dexNodes="30"/></Overrides>
<Sockets><Socket nodeId="40" itemId="1"/></Sockets></Spec></Tree>
<Skills><SkillSet id="1"><Skill><Gem gemId="a" nameSpec="old"/></Skill></SkillSet></Skills>
<Items><Item id="1">Пример</Item><ItemSet id="1"/></Items><Notes>Заметка</Notes></PathOfBuilding2>`
	doc, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	old, _ := doc.Export()
	edit := LeagueEdit{Tree: "1.0.0", Class: 1, Revision: "verified", Nodes: map[int]int{10: 20, 20: 30, 30: 10, 40: 44}, Names: map[string]string{"a": "new"}}
	dst, err := doc.WithLeague(edit)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := dst.Export()
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`treeVersion="1.0.0"`, `WeaponSet1 nodes="30"`, `WeaponSet2 nodes="10"`, `intNodes="30"`, `dexNodes="10"`, `nodeId="44"`, `nameSpec="new"`, `dataRevision="verified"`, "Заметка"} {
		if !strings.Contains(string(raw), part) {
			t.Fatalf("нет %s в %s", part, raw)
		}
	}
	original, _ := doc.Export()
	if string(original) != string(old) || strings.Contains(string(raw), "PlayerStat") {
		t.Fatal("изменён оригинал или остался старый расчёт")
	}
	delete(edit.Nodes, 40)
	if _, err = doc.WithLeague(edit); err == nil {
		t.Fatal("пропущен потерянный узел")
	}
}
