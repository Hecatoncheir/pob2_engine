package build

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type Issue struct {
	Code    string `json:"code"`
	Path    string `json:"path"`
	Message string `json:"message"`
}

type Gem struct {
	SupportSockets *int   `json:"support_socket_count,omitempty"`
	VariantID      string `json:"variant_id"`
	ID             string `json:"id"`
	Name           string `json:"name"`
	SkillID        string `json:"skill_id"`
	Level          int    `json:"level"`
	Quality        int    `json:"quality"`
	Enabled        bool   `json:"enabled"`
	StatSet        int    `json:"stat_set"`
	Corrupted      bool   `json:"corrupted"`
}

type Group struct {
	RotationPriority int    `json:"rotation_priority,omitempty"`
	MinionCount      int    `json:"minion_count,omitempty"`
	MinionLevel      int    `json:"minion_level,omitempty"`
	ExcludeFromDPS   bool   `json:"exclude_from_dps,omitempty"`
	ID               int    `json:"id"`
	Label            string `json:"label"`
	Enabled          bool   `json:"enabled"`
	MainSkill        int    `json:"main_skill"`
	Gems             []Gem  `json:"gems"`
}

type Item struct {
	ID  int    `json:"id"`
	Raw string `json:"raw"`
}

type ConfigValue struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type ActiveSets struct {
	Skills int `json:"skills"`
	Items  int `json:"items"`
	Tree   int `json:"tree"`
	Config int `json:"config"`
}

// Model содержит выбранные входы; остальные наборы сохраняются в Document.
type Model struct {
	TargetVersion      string                        `json:"target_version"`
	TreeVersion        string                        `json:"tree_version"`
	Class              string                        `json:"class"`
	ClassID            int                           `json:"class_id"`
	Ascendancy         string                        `json:"ascendancy"`
	AscendancyID       int                           `json:"ascendancy_id"`
	Level              int                           `json:"level"`
	MainGroup          int                           `json:"main_group"`
	WeaponSet          int                           `json:"weapon_set"`
	ActiveSets         ActiveSets                    `json:"active_sets"`
	Groups             []Group                       `json:"groups"`
	Items              []Item                        `json:"items"`
	Slots              map[string]int                `json:"slots"`
	Nodes              []int                         `json:"nodes"`
	PassiveChoices     map[string]int                `json:"passive_choices,omitempty"`
	PassiveAttributes  map[string]PassiveAttribute   `json:"passive_attributes,omitempty"`
	PassiveAllocations map[string]TreeAllocationMode `json:"passive_allocations,omitempty"`
	PassiveJewels      map[string]int                `json:"passive_jewels,omitempty"`
	PartyAura          string                        `json:"party_aura,omitempty"`
	Config             map[string]ConfigValue        `json:"config"`
	Issues             []Issue                       `json:"issues"`
}

func integer(value, path string, minimum, maximum int) (int, error) {
	number, err := strconv.Atoi(value)
	if err != nil || number < minimum || number > maximum {
		return 0, fmt.Errorf("неверное целое число %s", path)
	}
	return number, nil
}

func boolean(value, path string) (bool, error) {
	if value == "true" {
		return true, nil
	}
	if value == "false" || value == "nil" {
		return false, nil
	}
	return false, fmt.Errorf("неверное булево значение %s", path)
}

func (m *Model) issue(path, message string) {
	m.Issues = append(m.Issues, Issue{Code: "unsupported_xml", Path: path, Message: message})
}

func mainGroup(info *element) (int, error) {
	if id, err := strconv.Atoi(info.attr("mainSkillIndex", "")); err == nil && id >= 1 && id <= 100 {
		return id, nil
	}
	return integer(info.attr("mainSocketGroup", "1"), "Build/mainSocketGroup", 1, 100)
}

func (d *Document) readParty(m *Model) {
	for _, party := range d.root.children("Party") {
		for _, entry := range party.children("ImportedBuffs") {
			if entry.attr("name", "") == "Aura" {
				m.PartyAura = entry.content()
			} else {
				m.issue("Party", "Этот вид эффекта группы пока не поддерживается.")
			}
		}
	}
}

func (d *Document) Model() (Model, error) {
	m := Model{WeaponSet: 1, Slots: make(map[string]int), Config: make(map[string]ConfigValue),
		Groups: []Group{}, Items: []Item{}, Nodes: []int{}, Issues: []Issue{}}
	info, err := d.root.child("Build")
	if err != nil {
		return m, err
	}
	if info == nil {
		return m, fmt.Errorf("в XML нет Build")
	}
	m.Class, m.Ascendancy, m.TargetVersion = info.attr("className", ""), info.attr("ascendClassName", "None"), info.attr("targetVersion", "")
	if m.Class == "" {
		return m, fmt.Errorf("в XML не указан класс")
	}
	m.Level, err = integer(info.attr("level", ""), "Build/level", 1, 100)
	if err != nil {
		return m, err
	}
	if info.attr("mainSkillIndex", "") != "" || info.attr("mainSocketGroup", "") != "" {
		m.MainGroup, err = mainGroup(info)
	}
	if err != nil {
		return m, err
	}
	if err := d.readModelSections(&m); err != nil {
		return m, err
	}
	m.MainGroup = max(1, m.MainGroup)
	d.readParty(&m)
	d.findExtensions(&m)
	return m, nil
}

func (d *Document) readModelSections(m *Model) error {
	for _, section := range []struct {
		name  string
		parse func(*element) error
	}{
		{"Tree", m.readTree}, {"Items", m.readItems}, {"Skills", m.readSkills}, {"Config", m.readConfig},
	} {
		node, err := d.root.child(section.name)
		if err != nil {
			return err
		}
		if node == nil {
			m.issue(section.name, "отсутствует секция")
			continue
		}
		if err := section.parse(node); err != nil {
			return err
		}
	}
	return nil
}

func selectedByID(parent *element, child, attribute string) (*element, int, error) {
	id, err := integer(parent.attr(attribute, "1"), attribute, 1, 1000)
	if err != nil {
		return nil, 0, err
	}
	var selected *element
	seen := make(map[int]bool)
	for _, node := range parent.children(child) {
		value, err := integer(node.attr("id", "1"), child+"/id", 1, 1000)
		if err != nil {
			return nil, 0, err
		}
		if seen[value] {
			return nil, 0, fmt.Errorf("повтор id набора %s", child)
		}
		seen[value] = true
		if value == id {
			selected = node
		}
	}
	if selected == nil {
		return nil, 0, fmt.Errorf("не найден выбранный набор %s %d", child, id)
	}
	return selected, id, nil
}

func activeTreeSpec(tree *element) (*element, int, error) {
	id, err := integer(tree.attr("activeSpec", "1"), "Tree/activeSpec", 1, 1000)
	if err != nil {
		return nil, 0, err
	}
	specs := tree.children("Spec")
	if id > len(specs) {
		return nil, 0, fmt.Errorf("не найдена выбранная спецификация дерева")
	}
	return specs[id-1], id, nil
}

func (m *Model) readTree(tree *element) error {
	node, id, err := activeTreeSpec(tree)
	if err != nil {
		return err
	}
	m.ActiveSets.Tree, m.TreeVersion = id, node.attr("treeVersion", "")
	// Экспорт poe.ninja сокращает минорную версию дерева до 1_0.
	// Не меняем исходный документ и не расширяем соответствие на другие лиги.
	switch m.TreeVersion {
	case "1_0":
		m.TreeVersion = "1.0.0"
	case "1_0_1":
		m.TreeVersion = "1.0.1"
	}
	m.ClassID, err = integer(node.attr("classId", ""), "Spec/classId", 1, 100)
	if err != nil {
		return err
	}
	if err := m.checkClassIdentity(node); err != nil {
		return err
	}
	m.AscendancyID, err = integer(node.attr("ascendClassId", "0"), "Spec/ascendClassId", 0, 100)
	if err != nil {
		return err
	}
	m.Nodes, err = readPassiveNodes(node.attr("nodes", ""))
	if err == nil {
		m.PassiveChoices = readPassiveChoices(node.attr("masteryEffects", ""))
		m.PassiveAttributes = readTreeAttributes(node, m.Nodes)
		m.PassiveAllocations, _ = readTreeAllocations(node, m.Nodes)
		m.PassiveJewels = readTreeJewels(node)
	}
	return err
}

func readPassiveNodes(raw string) ([]int, error) {
	nodes, err := parsePassiveNodes(raw)
	sort.Ints(nodes)
	return nodes, err
}

func parsePassiveNodes(raw string) ([]int, error) {
	seen := make(map[int]bool)
	var nodes []int
	for _, value := range strings.Split(raw, ",") {
		if strings.TrimSpace(value) == "" {
			continue
		}
		id, err := integer(strings.TrimSpace(value), "Spec/nodes", 1, 1000000)
		if err != nil {
			return nil, err
		}
		if seen[id] {
			return nil, fmt.Errorf("повтор пассива %d", id)
		}
		seen[id] = true
		nodes = append(nodes, id)
	}
	return nodes, nil
}

func (m *Model) checkClassIdentity(spec *element) error {
	value := spec.attr("classInternalId", "")
	if value == "" {
		return nil
	}
	id, err := integer(value, "Spec/classInternalId", 1, 100)
	if err != nil {
		return err
	}
	if id != m.ClassID {
		m.issue("Tree/Spec/classInternalId", "идентификаторы класса противоречат друг другу")
	}
	return nil
}

func (m *Model) readItems(items *element) error {
	set, id, err := selectedByID(items, "ItemSet", "activeItemSet")
	if err != nil {
		return err
	}
	m.ActiveSets.Items = id
	m.WeaponSet, err = selectedWeaponSet(set, items)
	if err != nil {
		return err
	}
	seen := make(map[int]bool)
	if err := m.readItemList(items, seen); err != nil {
		return err
	}
	return m.readSlots(set, seen)
}

// Редактор переключает оружие флагами. У уже сохранённого этапа
// числовое поле может по-прежнему указывать на первый набор.
func selectedWeaponSet(set, items *element) (int, error) {
	for _, node := range []*element{set, items} {
		if node.attr("useSecondWeaponSet", "") != "" || node.attr("useThirdWeaponSet", "") != "" {
			return weaponFlags(node)
		}
		if id := node.attr("weaponSet", ""); id != "" {
			return integer(id, "ItemSet/weaponSet", 1, 3)
		}
	}
	return 1, nil
}

func weaponFlags(set *element) (int, error) {
	second, err := boolean(set.attr("useSecondWeaponSet", "false"), "ItemSet/useSecondWeaponSet")
	if err != nil {
		return 0, err
	}
	third, err := boolean(set.attr("useThirdWeaponSet", "false"), "ItemSet/useThirdWeaponSet")
	if err != nil {
		return 0, err
	}
	if second && third {
		return 0, fmt.Errorf("одновременно выбраны два набора оружия")
	}
	if third {
		return 3, nil
	}
	if second {
		return 2, nil
	}
	return 1, nil
}

func (m *Model) readItemList(items *element, seen map[int]bool) error {
	for _, node := range items.children("Item") {
		id, err := integer(node.attr("id", ""), "Item/id", 1, 1000000)
		if err != nil {
			return err
		}
		if seen[id] {
			return fmt.Errorf("повтор предмета %d", id)
		}
		seen[id] = true
		m.Items = append(m.Items, Item{ID: id, Raw: strings.TrimSpace(node.content())})
	}
	sort.Slice(m.Items, func(i, j int) bool { return m.Items[i].ID < m.Items[j].ID })
	return nil
}

func (m *Model) readSlots(set *element, seen map[int]bool) error {
	for _, node := range set.children("Slot") {
		name := node.attr("name", "")
		if _, exists := m.Slots[name]; exists || name == "" {
			return fmt.Errorf("пустой или повторный слот")
		}
		id, err := integer(node.attr("itemId", "0"), "Slot/itemId", 0, 1000000)
		if err != nil {
			return err
		}
		if id > 0 && !seen[id] {
			return fmt.Errorf("слот %s ссылается на неизвестный предмет", name)
		}
		m.Slots[name] = id
	}
	return nil
}

func (m *Model) readSkills(skills *element) error {
	set, id, err := selectedByID(skills, "SkillSet", "activeSkillSet")
	if err != nil {
		return err
	}
	m.ActiveSets.Skills = id
	if m.MainGroup == 0 {
		m.MainGroup, err = mainGroup(set)
		if err != nil {
			return err
		}
	}
	groups := activeSkillGroups(set)
	// При экспорте без выбранной ротации все отметки бывают nil.
	// Включаем только основное умение, сохраняя явные исключения.
	unset := true
	for i, node := range groups {
		unset = unset && node.attr("includeInFullDPS", "") == "nil"
		group, err := readSkillGroup(node, i+1)
		if err != nil {
			return err
		}
		m.Groups = append(m.Groups, group)
	}
	if unset && m.MainGroup > 0 && m.MainGroup <= len(m.Groups) {
		m.Groups[m.MainGroup-1].ExcludeFromDPS = false
	}
	return nil
}

func readSkillGroup(node *element, id int) (Group, error) {
	group := Group{ID: id, Label: node.attr("label", ""), Gems: []Gem{}}
	var err error
	group.Enabled, err = boolean(node.attr("enabled", "true"), "Skill/enabled")
	if err != nil {
		return group, err
	}
	include, err := boolean(node.attr("includeInFullDPS", "true"), "Skill/includeInFullDPS")
	if err != nil {
		return group, err
	}
	group.RotationPriority, err = integer(node.attr("rotationPriority", "0"), "Skill/rotationPriority", 0, 100)
	if err != nil {
		return group, err
	}
	group.MinionCount, err = integer(node.attr("minionCount", "0"), "Skill/minionCount", 0, 100)
	if err != nil {
		return group, err
	}
	group.MinionLevel, err = integer(node.attr("minionLevel", "0"), "Skill/minionLevel", 0, 100)
	if err != nil {
		return group, err
	}
	group.ExcludeFromDPS = !include
	mainSkill := node.attr("mainActiveSkill", "1")
	if mainSkill == "nil" {
		// SkillsTab:Save записывает nil у групп без выбранного активного умения.
		// SkillsTab:LoadSkill при этом выбирает индекс 1.
		mainSkill = "1"
	}
	group.MainSkill, err = integer(mainSkill, "Skill/mainActiveSkill", 1, 100)
	if err != nil {
		return group, err
	}
	for _, child := range node.children("Gem") {
		gem, err := readGem(child)
		if err != nil {
			return group, err
		}
		group.Gems = append(group.Gems, gem)
	}
	if len(group.Gems) > 0 && group.Gems[0].SupportSockets != nil && len(group.Gems)-1 > *group.Gems[0].SupportSockets {
		return group, fmt.Errorf("группа %d содержит больше камней, чем открытых ячеек поддержки", id)
	}
	return group, nil
}

func readGem(node *element) (Gem, error) {
	gem := Gem{ID: node.attr("gemId", ""), VariantID: node.attr("variantId", ""), Name: node.attr("nameSpec", ""), SkillID: node.attr("skillId", "")}
	var err error
	if value := node.attr("pob2SupportSocketCount", ""); value != "" {
		count, err := integer(value, "Gem/pob2SupportSocketCount", 0, 11)
		if err != nil {
			return gem, err
		}
		gem.SupportSockets = &count
	}
	gem.Level, err = integer(node.attr("level", "1"), "Gem/level", 1, 100)
	if err != nil {
		return gem, err
	}
	gem.Quality, err = integer(node.attr("quality", "0"), "Gem/quality", 0, 100)
	if err != nil {
		return gem, err
	}
	gem.Enabled, err = boolean(node.attr("enabled", "true"), "Gem/enabled")
	if err != nil {
		return gem, err
	}
	gem.Corrupted, err = boolean(node.attr("corrupted", "false"), "Gem/corrupted")
	if err != nil {
		return gem, err
	}
	value := node.attr("statSetIndex", "1")
	if value == "nil" {
		value = "1"
	}
	for _, set := range node.children("StatSetIndex") {
		id := set.attr("grantedEffect", "")
		if id != "" && (id == gem.ID || id == gem.SkillID) {
			value = set.attr("index", value)
			break
		}
	}
	gem.StatSet, err = integer(value, "Gem/statSetIndex", 1, 100)
	return gem, err
}

func configValue(node *element) (ConfigValue, error) {
	result := ConfigValue{}
	for _, attr := range node.attrs {
		switch attr.Name.Local {
		case "boolean", "number", "string":
			if result.Type != "" {
				return result, fmt.Errorf("несколько типов значения Config/Input")
			}
			result = ConfigValue{Type: attr.Name.Local, Value: attr.Value}
		}
	}
	return validConfigValue(result)
}

func validConfigValue(result ConfigValue) (ConfigValue, error) {
	if result.Type == "" {
		return result, fmt.Errorf("не указан тип Config/Input")
	}
	if result.Type == "boolean" {
		if _, err := boolean(result.Value, "Config/Input"); err != nil {
			return result, err
		}
	}
	if result.Type == "number" {
		number, err := strconv.ParseFloat(result.Value, 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return result, fmt.Errorf("неверное число Config/Input")
		}
		result.Value = strconv.FormatFloat(number, 'g', -1, 64)
	}
	return result, nil
}

// Только эквивалентные условия. Например, число соседей в радиусе
// и число дополнительных целей для снарядов имеют разный смысл.
func configName(name string) string {
	switch name {
	case "conditionBeenHitRecently":
		return "hitRecently"
	case "conditionCritRecently":
		return "critRecently"
	case "conditionEnemyBleeding":
		return "enemyBleeding"
	case "conditionEnemyChilled":
		return "enemyChilled"
	case "conditionEnemyIgnited":
		return "enemyIgnited"
	case "conditionEnemyFrozen":
		return "enemyFrozen"
	case "conditionEnemyShocked":
		return "enemyShocked"
	case "conditionEnemyDazed":
		return "enemyDazed"
	}
	return name
}

func (m *Model) readConfig(config *element) error {
	set, id, err := selectedByID(config, "ConfigSet", "activeConfigSet")
	if err != nil {
		return err
	}
	m.ActiveSets.Config = id
	for _, input := range set.children("Input") {
		name := configName(input.attr("name", ""))
		if _, exists := m.Config[name]; name == "" || exists {
			return fmt.Errorf("пустой или повторный параметр Config/Input")
		}
		value, err := configValue(input)
		if err != nil {
			return err
		}
		m.Config[name] = value
	}
	return nil
}

// CompatibleTree разрешает переход внутри проверенного патча. Номера
// сохранившихся позиций 1.0.0 не изменились. Удалённые узлы проверяются
// при расчёте связности и не дают бонусов.
func CompatibleTree(from, to string) bool {
	return from == to || from == "1.0.0" && to == "1.0.1"
}
