package build

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

type layout struct{ attributes, children string }

// Известные поля перечислены явно: расширения сохраняются, но не теряются в расчёте.
var layouts = map[string]layout{
	"PathOfBuilding2":    {"", "Build Items Tree Skills Config Calcs Notes TreeView Party Import"},
	"Build":              {"dataRevision level className ascendClassName targetVersion mainSocketGroup mainSkillIndex characterLevelAutoMode viewMode", "PlayerStat MinionStat FullDPSSkill Buffs TimelessData"},
	"Buffs":              {"buffList combatList curseList", ""},
	"TimelessData":       {"searchList searchListFallback devotionVariant1 devotionVariant2 socketFilterDistance", ""},
	"Import":             {"exportParty", ""},
	"Items":              {"activeItemSet weaponSet useSecondWeaponSet useThirdWeaponSet showStatDifferences", "Item ItemSet TradeSearchWeights"},
	"TradeSearchWeights": {"", "Stat"},
	"Stat":               {"label stat weightMult", ""},
	"Item":               {"id", "ModRange"},
	"ModRange":           {"id range", ""},
	"ItemSet":            {"id title weaponSet useSecondWeaponSet useThirdWeaponSet", "Slot"},
	"Slot":               {"name itemId itemPbURL", ""},
	"Tree":               {"activeSpec", "Spec"},
	"Spec":               {"treeVersion secondaryAscendClassId classInternalId classId ascendancyInternalId ascendClassId nodes masteryEffects title", "URL Sockets Overrides WeaponSet1 WeaponSet2 WeaponSet3"},
	"WeaponSet1":         {"nodes", ""},
	"WeaponSet2":         {"nodes", ""},
	"WeaponSet3":         {"nodes", ""},
	"URL":                {"", ""},
	"Sockets":            {"", "Socket"},
	"Socket":             {"nodeId itemId", ""},
	"Overrides":          {"", "AttributeOverride"},
	"AttributeOverride":  {"strNodes dexNodes intNodes", ""},
	"Skills":             {"activeSkillSet defaultGemLevel defaultGemQuality sortGemsByDPSField sortGemsByDPS showSupportGemTypes showLegacyGems", "SkillSet"},
	"SkillSet":           {"id title mainSocketGroup", "Skill"},
	"Skill":              {"enabled rotationPriority minionCount minionLevel mainActiveSkill mainActiveSkillCalcs includeInFullDPS label source slot set1 set2 removed removedSource removedSlot removedSkillId", "Gem"},
	"Gem":                {"quality pob2SupportSocketCount corruptLevel corrupted level gemId enabled enableGlobal1 enableGlobal2 statSetIndex statSetIndexCalcs count nameSpec skillId variantId", "StatSetIndex"},
	"StatSetIndex":       {"grantedEffect index", ""},
	"Config":             {"activeConfigSet", "ConfigSet"},
	"ConfigSet":          {"id title", "Input Placeholder CustomModifierBlock"},
	"Input":              {"name boolean number string", ""},
	"Placeholder":        {"name number", ""},
	"Party":              {"ShowAdvanceTools append destination", "ImportedBuffs"},
	"ImportedBuffs":      {"name", ""},

	"CustomModifierBlock": {"title enabled", ""},
}

func containsWord(words, value string) bool {
	for _, word := range strings.Fields(words) {
		if word == value {
			return true
		}
	}
	return false
}

func (d *Document) findExtensions(m *Model) {
	inspectExtensions(d.root, "", m, true)
}

func inspectExtensions(node *element, parent string, model *Model, active bool) {
	active = active && activeElement(node, model)
	firstIssue := len(model.Issues)
	inspectElement(node, parent, model, active)
	retainInactiveIssues(model, firstIssue, active)
}

func inspectElement(node *element, parent string, model *Model, active bool) {
	name := node.name.Local
	path := parent + "/" + name
	if isNonCalculationSection(name) {
		return
	}
	schema, known := layouts[name]
	if !known || node.name.Space != "" {
		model.issue(path, "неизвестная секция XML сохранена")
		return
	}
	inspectAttributes(node, path, schema.attributes, model)
	inspectSpecialValues(node, path, model)
	inspectChildren(node, path, schema.children, model, active)
}

func retainInactiveIssues(model *Model, first int, active bool) {
	if active {
		return
	}
	for index := first; index < len(model.Issues); index++ {
		model.Issues[index].Code = "retained_inactive_xml"
	}
}

func isNonCalculationSection(name string) bool {
	switch name {
	case "Calcs", "Notes", "TreeView", "PlayerStat", "MinionStat", "FullDPSSkill":
		return true
	default:
		return false
	}
}

func inspectAttributes(node *element, path, known string, model *Model) {
	for _, attribute := range node.attrs {
		if attribute.Name.Space != "" || !containsWord(known, attribute.Name.Local) {
			model.issue(path+"/@"+attribute.Name.Local, "неизвестный атрибут XML сохранён")
		}
	}
}

func inspectChildren(node *element, path, known string, model *Model, active bool) {
	specIndex := 0
	for _, part := range node.parts {
		child := part.element
		if child == nil {
			continue
		}
		if !containsWord(known, child.name.Local) {
			model.issue(path+"/"+child.name.Local, "неизвестное содержимое XML сохранено")
			continue
		}
		childActive := active
		if node.name.Local == "Tree" && child.name.Local == "Spec" {
			specIndex++
			childActive = active && specIndex == model.ActiveSets.Tree
		}
		inspectExtensions(child, path, model, childActive)
	}
}

func activeElement(node *element, model *Model) bool {
	selected := 0
	switch node.name.Local {
	case "Skill", "Gem":
		enabled, err := boolean(node.attr("enabled", "true"), "enabled")
		return err == nil && enabled
	case "SkillSet":
		selected = model.ActiveSets.Skills
	case "ItemSet":
		selected = model.ActiveSets.Items
	case "ConfigSet":
		selected = model.ActiveSets.Config
	case "Item":
		for _, id := range model.Slots {
			if node.attr("id", "") == strconv.Itoa(id) {
				return true
			}
		}
		return false
	default:
		return true
	}
	return node.attr("id", "1") == strconv.Itoa(selected)
}

func inspectJewel(node *element, path string, m *Model) {
	raw := node.attr("itemId", "0")
	if raw == "0" {
		return
	}
	key := node.attr("nodeId", "")
	position, _ := strconv.Atoi(key)
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 || m.PassiveJewels[key] != id || !slices.Contains(m.Nodes, position) {
		m.issue(path, "Самоцвет не соответствует выбранному гнезду дерева.")
	}
}

func inspectSpecialValues(node *element, path string, model *Model) {
	switch node.name.Local {
	case "ModRange":
		inspectModRange(node, path, model)
	case "Spec":
		inspectSpecOptions(node, path, model)
	case "Socket":
		inspectJewel(node, path, model)
	case "AttributeOverride":
		inspectAttributeOverride(node, path, model)
	case "Gem":
		inspectGemOptions(node, path, model)
	case "Build":
		if node.attr("characterLevelAutoMode", "false") == "true" {
			model.issue(path, "автоматический уровень персонажа пока не поддерживается")
		}
	case "Party":
		if node.attr("append", "false") != "false" {
			model.issue(path, "внешние эффекты группы пока не поддерживаются")
		}
	}
}

func inspectModRange(node *element, path string, model *Model) {
	id, idError := strconv.Atoi(node.attr("id", ""))
	value, valueError := strconv.ParseFloat(node.attr("range", ""), 64)
	if idError != nil || id < 1 || valueError != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1 {
		model.issue(path, "неверные параметры диапазона свойства предмета")
	}
}

func inspectSpecOptions(node *element, path string, model *Model) {
	if id := node.attr("ascendancyInternalId", ""); id != "" && id != node.attr("ascendClassId", "0") {
		model.issue(path, "внутренний идентификатор возвышения пока не поддерживается")
	}
	if node.attr("masteryEffects", "") != "" {
		model.issue(path, "эффекты мастерства пока не поддерживаются")
	}
	if value := node.attr("secondaryAscendClassId", "nil"); value != "nil" && value != "0" {
		model.issue(path, "второе возвышение пока не поддерживается")
	}
}

func inspectAttributeOverride(node *element, path string, model *Model) {
	for _, attribute := range node.attrs {
		if attribute.Value != "" && len(model.PassiveAttributes) == 0 {
			model.issue(path, "Не удалось прочитать выбор характеристик пассивного дерева.")
			return
		}
	}
}

func inspectGemOptions(node *element, path string, model *Model) {
	if node.attr("count", "1") != "1" || node.attr("corruptLevel", "0") != "0" || node.attr("enableGlobal2", "false") == "true" {
		model.issue(path, "дополнительные режимы камня пока не поддерживаются")
	}
}
