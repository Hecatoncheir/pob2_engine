package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// При импорте не пересылаем в XML идентификатор учётной записи, имя и адреса изображений.
type characterInput struct {
	Class, Ascendancy, League string
	Level                     uint32
	Equipment, Skills         []characterItem
	Items, Jewels             []json.RawMessage
	Passives                  json.RawMessage
}
type characterTreeData struct {
	Hashes          []int
	Specialisations map[string][]int
	SkillOverrides  map[string]json.RawMessage `json:"skill_overrides"`
	QuestStats      []string                   `json:"quest_stats"`
}

type CharacterPreview struct {
	To         league.Version `json:"to"`
	Class      string         `json:"class"`
	Ascendancy string         `json:"ascendancy"`
	Level      int            `json:"level"`
	Equipment  int            `json:"equipment"`
	Skills     int            `json:"skills"`
	Passives   int            `json:"passives"`
	Skipped    []string       `json:"skipped"`
	Issues     []build.Issue  `json:"issues"`
	XML        string         `json:"xml"`
}

func (c *Calculator) GenerateCharacter(ctx context.Context, raw json.RawMessage) (string, error) {
	p, err := c.PreviewCharacter(ctx, raw)
	if err != nil {
		return "", err
	}
	if len(p.Skipped) > 0 {
		return "", fmt.Errorf("неполный импорт. Проверьте копию перед открытием. %s", strings.Join(p.Skipped, ". "))
	}
	return p.XML, nil
}

func decodeCharacter(raw []byte) (characterInput, error) {
	var wrapper struct{ Character json.RawMessage }
	var in characterInput
	if len(raw) > build.MaxXMLSize || json.Unmarshal(raw, &wrapper) != nil {
		return in, fmt.Errorf("нужен JSON персонажа GGG размером до 1 МиБ")
	}
	if len(wrapper.Character) > 0 {
		raw = wrapper.Character
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return in, fmt.Errorf("неверный формат персонажа GGG: %w", err)
	}
	if len(in.Skills) > 100 || len(in.Equipment) > len(slots) {
		return in, fmt.Errorf("слишком много групп умений или предметов")
	}
	if strings.TrimSpace(in.Class) == "" {
		return in, fmt.Errorf("укажите класс персонажа GGG")
	}
	return in, nil
}

func (c *Calculator) PreviewCharacter(ctx context.Context, raw json.RawMessage) (CharacterPreview, error) {
	p := CharacterPreview{To: LeagueVersion(), Skipped: []string{}}
	in, err := decodeCharacter(raw)
	if err != nil {
		return p, err
	}
	p.checkFields(in)
	class, err := c.characterClass(&in)
	if err != nil {
		return p, err
	}
	d, err := c.characterTree(ctx, in, class, &p)
	if err != nil {
		return p, err
	}
	d, err = c.importEquipment(ctx, d, in.Equipment, &p)
	if err != nil {
		return p, err
	}
	d, err = c.importSkills(ctx, d, in.Skills, &p)
	if err != nil {
		return p, err
	}
	m, err := d.Model()
	if err != nil {
		return p, err
	}
	p.Class, p.Ascendancy, p.Level = m.Class, m.Ascendancy, m.Level
	p.Equipment, p.Skills = len(m.Slots), len(m.Groups)
	r, err := c.calculateModel(ctx, m, calculation.Result{Stats: map[string]float64{}})
	if err != nil {
		return p, err
	}
	p.Issues = r.Issues
	out, err := d.Export()
	p.XML = string(out)
	return p, err
}

func (p *CharacterPreview) checkFields(in characterInput) {
	if in.League != "" && in.League != p.To.League {
		p.Skipped = append(p.Skipped, "Лига персонажа отличается. Копия рассчитывается по данным "+p.To.League)
	}
	if len(in.Items) > 0 {
		p.Skipped = append(p.Skipped, "Поле items не импортируется. Для надетых вещей используйте equipment")
	}
	if len(in.Jewels) > 0 {
		p.Skipped = append(p.Skipped, fmt.Sprintf("Самоцветы без подтверждённых гнёзд пропущены (%d)", len(in.Jewels)))
	}
}

func (c *Calculator) characterClass(in *characterInput) (native.Class, error) {
	for _, class := range c.classes {
		if strings.EqualFold(class.Name, in.Class) {
			return class, nil
		}
		for _, name := range class.Ascensions {
			if name != "" && strings.EqualFold(name, in.Class) && (in.Ascendancy == "" || strings.EqualFold(name, in.Ascendancy)) {
				in.Ascendancy = name
				return class, nil
			}
		}
	}
	return native.Class{}, fmt.Errorf("класс %q отсутствует в дереве GGG", in.Class)
}

func (p *CharacterPreview) readTree(raw json.RawMessage) (characterTreeData, error) {
	var tree characterTreeData
	if len(raw) == 0 || string(raw) == "null" {
		return tree, nil
	}
	if raw[0] == '[' {
		err := json.Unmarshal(raw, &tree.Hashes)
		return tree, err
	}
	if err := json.Unmarshal(raw, &tree); err != nil {
		return tree, err
	}
	if tree.Hashes == nil && tree.Specialisations == nil {
		return tree, fmt.Errorf("для дерева GGG нужен список passives.hashes")
	}
	if len(tree.SkillOverrides) > 0 {
		p.Skipped = append(p.Skipped, "Замены пассивов skill_overrides требуют ручной проверки")
	}
	if len(tree.QuestStats) > 0 {
		p.Skipped = append(p.Skipped, "Награды заданий quest_stats задайте в условиях")
	}
	return tree, nil
}
func (c *Calculator) characterTree(ctx context.Context, in characterInput, class native.Class, p *CharacterPreview) (*build.Document, error) {
	id := uint32(class.ID)
	xml, err := c.GenerateBuild(ctx, &id, in.Level)
	if err != nil {
		return nil, err
	}
	d, err := build.Parse([]byte(xml))
	if err != nil {
		return nil, err
	}
	if in.Ascendancy != "" && !strings.EqualFold(in.Ascendancy, "None") {
		d, err = c.importAscendancy(ctx, d, class, in.Ascendancy)
		if err != nil {
			return nil, err
		}
	}
	tree, err := p.readTree(in.Passives)
	if err != nil {
		return nil, err
	}
	if len(tree.Hashes) == 0 && len(tree.Specialisations) == 0 {
		return d, nil
	}
	return c.importPassives(d, tree, p)
}

func (c *Calculator) importAscendancy(ctx context.Context, d *build.Document, class native.Class, name string) (*build.Document, error) {
	index := slices.IndexFunc(class.Ascensions, func(s string) bool { return strings.EqualFold(s, name) })
	if index < 0 {
		return nil, fmt.Errorf("у класса %s нет восхождения %s", class.Name, name)
	}
	change, err := c.ResolveTreeClass(ctx, d, build.TreeClassEdit{ClassID: class.ID, AscendancyID: index + 1})
	if err != nil {
		return nil, err
	}
	return d.WithResolvedTreeClass(change)
}

func (c *Calculator) importPassives(d *build.Document, tree characterTreeData, p *CharacterPreview) (*build.Document, error) {
	m, err := d.Model()
	if err != nil {
		return nil, err
	}
	modes, err := importWeaponModes(m, tree)
	if err != nil {
		return nil, err
	}
	ids := append(tree.Hashes, tree.Specialisations["set1"]...)
	ids = append(ids, tree.Specialisations["set2"]...)
	ids = append(ids, tree.Specialisations["set3"]...)
	change := passiveImport(m, ids, modes)
	p.Passives = len(change.Added)
	if p.Passives == 0 {
		return d, nil
	}
	d, err = d.WithResolvedTreeEdit(change)
	if err != nil {
		return nil, err
	}
	d, err = c.importQuestFlags(d, m, change.Added)
	if err != nil {
		return nil, err
	}
	m, err = d.Model()
	if err != nil {
		return nil, err
	}
	if _, invalid := c.connected(m); len(invalid) > 0 {
		return nil, fmt.Errorf("проверьте недоступные или отсоединённые пассивы %v", invalid)
	}
	return d, nil
}

// В ответе GGG уже выделенная позиция подтверждает открытие ветви.
// Локальный XML сам по себе такого подтверждения не даёт.
func (c *Calculator) importQuestFlags(d *build.Document, m build.Model, ids []int) (*build.Document, error) {
	seen := map[string]bool{}
	for _, id := range ids {
		p, err := native.Lookup(m.Class, m.AscendancyID, id)
		if err != nil || p.QuestFlag == "" || seen[p.QuestFlag] {
			continue
		}
		seen[p.QuestFlag] = true
		edit := build.ConfigEdit{Name: p.QuestFlag, Value: &build.ConfigValue{Type: "boolean", Value: "true"}}
		d, err = d.Edited(build.Edit{Config: &edit}, c.data)
		if err != nil {
			return nil, err
		}
	}
	return d, nil
}

func importWeaponModes(m build.Model, tree characterTreeData) (map[int]build.TreeAllocationMode, error) {
	modes := map[int]build.TreeAllocationMode{}
	sets := map[string]build.TreeAllocationMode{"set1": build.AllocationWeaponSet1, "set2": build.AllocationWeaponSet2, "set3": build.AllocationWeaponSet3}
	m.Nodes = tree.Hashes
	if len(tree.Specialisations["set3"]) > 0 && !m.HasThirdWeaponSet() {
		return nil, fmt.Errorf("третий набор требует узел 50042")
	}
	for key, list := range tree.Specialisations {
		if len(list) > 0 && sets[key] == "" {
			return nil, fmt.Errorf("неподдерживаемая специализация дерева %q", key)
		}
		if err := assignImportedNodes(modes, list, sets[key]); err != nil {
			return nil, err
		}
	}
	return modes, nil
}

func assignImportedNodes(modes map[int]build.TreeAllocationMode, nodes []int, set build.TreeAllocationMode) error {
	for _, id := range nodes {
		if old, ok := modes[id]; ok && old != set {
			return fmt.Errorf("узел %d одновременно в двух наборах", id)
		}
		modes[id] = set
	}
	return nil
}

func passiveImport(m build.Model, ids []int, modes map[int]build.TreeAllocationMode) build.PassiveChange {
	var change build.PassiveChange
	seen := map[int]bool{}
	for _, id := range m.Nodes {
		seen[id] = true
	}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		mode := modes[id]
		if mode == "" {
			mode = build.AllocationCommon
		}
		change.Added = append(change.Added, id)
		change.Allocations = append(change.Allocations, build.PassiveAllocationChange{NodeID: id, After: mode})
	}
	return change
}

// RefreshCharacter строит копию из ответа GGG. Загружать текущий документ в
// рабочую сессию для этого не нужно.
func (c *Calculator) RefreshCharacter(ctx context.Context, payload []byte) (CharacterPreview, error) {
	var request struct {
		Build string
		Data  json.RawMessage
	}
	var empty CharacterPreview
	if len(payload) > build.MaxXMLSize || json.Unmarshal(payload, &request) != nil || request.Build == "" || len(request.Data) == 0 {
		return empty, fmt.Errorf("нужны XML сборки в build и JSON персонажа в data, всего до 1 МиБ")
	}
	source, err := build.Parse([]byte(request.Build))
	if err != nil {
		return empty, err
	}
	p, err := c.PreviewCharacter(ctx, request.Data)
	if err != nil {
		return empty, err
	}
	fresh, err := build.Parse([]byte(p.XML))
	if err != nil {
		return empty, err
	}
	copy, err := source.ConfirmProgression(fresh, fresh, build.ProgressionEdit{})
	if err != nil {
		return empty, fmt.Errorf("не удалось перенести план и заметки: %w", err)
	}
	xml, err := copy.Export()
	if err != nil {
		return empty, err
	}
	if len(xml) > build.MaxXMLSize {
		return empty, fmt.Errorf("копия с планом превышает 1 МиБ")
	}
	p.XML = string(xml)
	return p, nil
}
