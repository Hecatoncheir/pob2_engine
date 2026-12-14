package build

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestLeaguePlanMovesSnapshots(t *testing.T) {
	const input = `<PathOfBuilding2><Build className="Witch" level="40"/><Tree><Spec classId="1" treeVersion="0.5.5" nodes="10,20,30,40"/></Tree><Skills><SkillSet id="1"/></Skills></PathOfBuilding2>`
	doc, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{
		"level": 16, "nodes": []int{40, 20, 10, 30}, "keyNodes": []int{30, 40}, "completed": true, "note": "Сначала щит", "tasks": []any{map[string]any{"text": "Поиск", "done": false}},
		"allocation": `<Spec><WeaponSet1 nodes="20"/><WeaponSet2 nodes="30"/><Overrides><AttributeOverride intNodes="20" dexNodes="30"/></Overrides></Spec>`,
		"skills":     `<SkillSet id="3"><Skill><Gem gemId="a" nameSpec="old"/></Skill></SkillSet>`,
		"equipment":  `<Equipment><ItemSet id="2"/><Sockets><Socket nodeId="40" itemId="1"/></Sockets><Item id="1">Пример</Item></Equipment>`,
	}
	raw, err := json.Marshal(map[string]any{"schema": 1, "tree": "0.5.5", "class": "Witch", "steps": []any{fields}})
	if err != nil {
		t.Fatal(err)
	}
	doc.progression = progressionCommentPrefix + base64.StdEncoding.EncodeToString(raw) + " "
	old, _ := doc.Export()
	edit := LeagueEdit{Tree: "1.0.0", Class: 1, Nodes: map[int]int{10: 20, 20: 30, 30: 10, 40: 44}, Names: map[string]string{"a": "new"}}
	review := LeagueStageReview{
		Resolve: func(m Model) (LeagueEdit, error) {
			if len(m.Groups) != 1 || len(m.Items) != 1 || m.Level != 16 {
				t.Fatal("не разобран снимок")
			}
			return edit, nil
		},
		Check: func(m Model) error {
			if !slices.Equal(m.Nodes, []int{10, 20, 30, 44}) {
				t.Fatal(m.Nodes)
			}
			return nil
		},
	}
	dst, count, err := doc.WithLeaguePlan(edit, review)
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
	parent, _ := dst.Model()
	plan, err := decodeLeaguePlan(dst.progression, parent)
	if err != nil {
		t.Fatal(err)
	}
	step := plan.Steps[0]
	if !reflect.DeepEqual(step.Nodes, []int{44, 30, 20, 10}) || !slices.Equal(step.KeyNodes, []int{10, 44}) || !step.Completed || step.Note != "Сначала щит" || *step.Tasks[0].Done {
		t.Fatal("нарушен порядок или потеряны данные")
	}
	for _, key := range []string{`WeaponSet1 nodes="30"`, `WeaponSet2 nodes="10"`, `intNodes="30"`, `dexNodes="10"`} {
		if !strings.Contains(*step.Allocation, key) {
			t.Fatal(key)
		}
	}
	if !strings.Contains(*step.Skills, `nameSpec="new"`) || !strings.Contains(*step.Equipment, `nodeId="44"`) {
		t.Fatal("ошибка переноса экипировки и камней")
	}
	after, _ := doc.Export()
	if string(old) != string(after) {
		t.Fatal("изменился исходник")
	}
}
