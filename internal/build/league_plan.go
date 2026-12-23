package build

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Схема 1 совпадает с tree_progression_exchange.dart. При неизвестной
// схеме нельзя решить, есть ли в новых полях ссылки на старые позиции.
type leaguePlan struct {
	Schema int          `json:"schema"`
	Tree   string       `json:"tree"`
	Class  string       `json:"class"`
	Steps  []leagueStep `json:"steps"`
}

type leagueStep struct {
	Level     int    `json:"level"`
	Nodes     []int  `json:"nodes"`
	KeyNodes  []int  `json:"keyNodes,omitempty"`
	Title     string `json:"title,omitempty"`
	Note      string `json:"note,omitempty"`
	Completed bool   `json:"completed,omitempty"`
	Tasks     []struct {
		Text string `json:"text"`
		Done *bool  `json:"done"`
	} `json:"tasks,omitempty"`
	Allocation *string `json:"allocation,omitempty"`
	Skills     *string `json:"skills,omitempty"`
	Equipment  *string `json:"equipment,omitempty"`
}

// LeagueStageReview проверяет сохранённые данные этапа и связность нового дерева.
type LeagueStageReview struct {
	Resolve func(Model) (LeagueEdit, error)
	Check   func(Model) error
}

// VisitLeagueStages читает исходные этапы для снимка без переноса их узлов.
func (d *Document) VisitLeagueStages(visit func(Model) error) error {
	if d.progression == "" {
		return nil
	}
	parent, err := d.Model()
	if err != nil {
		return err
	}
	plan, err := decodeLeaguePlan(d.progression, parent)
	if err != nil {
		return err
	}
	for i, s := range plan.Steps {
		f, err := s.fragments(parent)
		if err == nil {
			var m Model
			m, err = s.model(parent, f)
			if err == nil {
				err = visit(m)
			}
		}
		if err != nil {
			return fmt.Errorf("этап %d, уровень %d — %w", i+1, s.Level, err)
		}
	}
	return nil
}

func (d *Document) WithLeaguePlan(change LeagueEdit, review LeagueStageReview) (*Document, int, error) {
	bare := *d
	bare.progression = ""
	dst, err := bare.WithLeague(change)
	if err != nil || d.progression == "" {
		return dst, 0, err
	}
	parent, err := bare.Model()
	if err != nil {
		return nil, 0, err
	}
	plan, err := decodeLeaguePlan(d.progression, parent)
	if err != nil {
		return nil, 0, err
	}
	for i := range plan.Steps {
		if err := plan.Steps[i].move(parent, review); err != nil {
			return nil, 0, fmt.Errorf("этап %d, уровень %d — %w", i+1, plan.Steps[i].Level, err)
		}
	}
	plan.Tree = change.Tree
	raw, err := json.Marshal(plan)
	if err != nil {
		return nil, 0, err
	}
	dst.progression = progressionCommentPrefix + base64.StdEncoding.EncodeToString(raw) + " "
	return dst, len(plan.Steps), nil
}

func decodeLeaguePlan(comment string, parent Model) (leaguePlan, error) {
	var p leaguePlan
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(comment, progressionCommentPrefix)))
	if err != nil || !utf8.Valid(raw) {
		return p, fmt.Errorf("повреждена запись плана прокачки")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil || dec.Decode(new(any)) != io.EOF || p.Schema != 1 || p.Steps == nil {
		return p, fmt.Errorf("неизвестный формат плана прокачки")
	}
	if p.Class != parent.Class || !CompatibleTree(p.Tree, parent.TreeVersion) && !CompatibleTree(parent.TreeVersion, p.Tree) {
		return p, fmt.Errorf("класс или дерево плана не совпадает со сборкой")
	}
	return p, nil
}

func (s *leagueStep) move(parent Model, review LeagueStageReview) error {
	if s.Level < 1 || s.Level > 100 || s.Nodes == nil {
		return fmt.Errorf("неверный уровень или список узлов")
	}
	for _, task := range s.Tasks {
		if strings.TrimSpace(task.Text) == "" || task.Done == nil {
			return fmt.Errorf("повреждена задача плана")
		}
	}
	fragments, err := s.fragments(parent)
	if err != nil {
		return err
	}
	m, err := s.model(parent, fragments)
	if err != nil {
		return err
	}
	change, err := review.Resolve(m)
	if err != nil {
		return err
	}
	if err = fragments.apply(s, change); err != nil {
		return err
	}
	m, err = s.model(parent, fragments)
	if err != nil {
		return err
	}
	return review.Check(m)
}

type stageFragments struct{ spec, skills, equipment *element }

func stageXML(text *string, name string) (*element, error) {
	if text == nil {
		return nil, nil
	}
	var p documentParser
	if err := p.read([]byte(*text)); err != nil {
		return nil, err
	}
	if p.root == nil || p.root.name.Local != name || p.root.name.Space != "" || p.progression != "" {
		return nil, fmt.Errorf("повреждён фрагмент %s", name)
	}
	return p.root, nil
}

func (s *leagueStep) fragments(parent Model) (stageFragments, error) {
	var f stageFragments
	var err error
	if f.spec, err = stageXML(s.Allocation, "Spec"); err != nil {
		return f, err
	}
	if f.spec == nil {
		f.spec = &element{}
		f.spec.name.Local = "Spec"
		f.spec.set("ascendClassId", strconv.Itoa(parent.AscendancyID))
	}
	if f.spec.attr("masteryEffects", "") != "" || f.spec.attr("secondaryAscendClassId", "0") != "0" {
		return f, fmt.Errorf("есть дополнительные ссылки на дерево")
	}
	f.spec.set("classId", strconv.Itoa(parent.ClassID))
	f.spec.set("nodes", formatPassiveNodes(s.Nodes))
	if f.skills, err = stageXML(s.Skills, "SkillSet"); err != nil {
		return f, err
	}
	f.equipment, err = stageXML(s.Equipment, "Equipment")
	return f, err
}

func wrapStage(node *element) *element {
	wrapped := &element{parts: []part{{element: node}}}
	if node.name.Local == "SkillSet" {
		wrapped.set("activeSkillSet", node.attr("id", "1"))
	}
	return wrapped
}

func (s *leagueStep) model(parent Model, f stageFragments) (Model, error) {
	m := Model{Class: parent.Class, Level: s.Level, Config: maps.Clone(parent.Config), PartyAura: parent.PartyAura, MainGroup: 1, Ascendancy: parent.Ascendancy, WeaponSet: 1, Slots: make(map[string]int)}
	if err := m.readTree(wrapStage(f.spec)); err != nil {
		return m, err
	}
	if m.AscendancyID == 0 {
		m.Ascendancy = "None"
	}
	if f.skills != nil {
		group, err := mainGroup(f.skills)
		if err != nil {
			return m, err
		}
		m.MainGroup = group
		if err := m.readSkills(wrapStage(f.skills)); err != nil {
			return m, err
		}
	}
	if f.equipment != nil {
		sets := f.equipment.children("ItemSet")
		if len(sets) != 1 {
			return m, fmt.Errorf("нужен один комплект экипировки")
		}
		collection := &element{parts: f.equipment.parts}
		if sockets := readTreeJewels(f.equipment); len(sockets) > 0 {
			m.PassiveJewels = sockets
		}
		for _, attr := range []string{"useSecondWeaponSet", "useThirdWeaponSet", "weaponSet"} {
			if v := f.equipment.attr(attr, ""); v != "" {
				collection.set(attr, v)
			}
		}
		collection.set("activeItemSet", sets[0].attr("id", "1"))
		if err := m.readItems(collection); err != nil {
			return m, err
		}
	}
	return m, nil
}

func stageSave(dst *string, n *element) error {
	if dst == nil {
		return nil
	}
	if n.name.Local == "Spec" {
		copyNode := *n
		copyNode.attrs = slices.DeleteFunc(slices.Clone(n.attrs), func(a xml.Attr) bool {
			return slices.Contains([]string{"classId", "classInternalId", "treeVersion", "nodes"}, a.Name.Local)
		})
		n = &copyNode
	}
	raw, err := (&Document{root: n}).canonical()
	if err == nil {
		*dst = string(raw)
	}
	return err
}

func (f stageFragments) apply(s *leagueStep, c LeagueEdit) error {
	if err := c.updateSpec(f.spec); err != nil {
		return err
	}
	for _, ids := range [][]int{s.Nodes, s.KeyNodes} {
		for i, node := range ids {
			if c.Nodes[node] == 0 {
				return fmt.Errorf("не найдена позиция %d", node)
			}
			ids[i] = c.Nodes[node]
		}
	}
	if f.skills != nil {
		c.renameGems(f.skills)
	}
	if f.equipment != nil {
		for _, sockets := range f.equipment.children("Sockets") {
			if err := c.children(sockets); err != nil {
				return err
			}
		}
	}
	if err := stageSave(s.Allocation, f.spec); err != nil {
		return err
	}
	if err := stageSave(s.Skills, f.skills); err != nil {
		return err
	}
	return stageSave(s.Equipment, f.equipment)
}
