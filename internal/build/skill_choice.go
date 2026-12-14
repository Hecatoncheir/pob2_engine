package build

import (
	"fmt"
	"strconv"
)

type SkillChoiceEdit struct {
	Control  string `json:"control"`
	OptionID int    `json:"option_id"`
}

type SkillChoiceChange struct {
	Group       int    `json:"group"`
	ActiveSkill int    `json:"active_skill"`
	Gem         int    `json:"gem"`
	Effect      string `json:"effect"`
	XML         string `json:"xml,omitempty"`
}

// Ноль возвращает настройку группы к значению по умолчанию.
func (e SkillChoiceEdit) GroupAttribute() string {
	switch e.Control {
	case "rotation_priority":
		return "rotationPriority"
	case "minion_count":
		return "minionCount"
	case "minion_level":
		return "minionLevel"
	}
	return ""
}

func (e SkillChoiceEdit) validate() error {
	if e.GroupAttribute() != "" && e.OptionID >= 0 && e.OptionID <= 100 {
		return nil
	}
	if e.OptionID < 1 || e.OptionID > 100 {
		return fmt.Errorf("неверный номер варианта умения")
	}
	switch e.Control {
	case "groups", "skills", "parts", "stat_sets":
		return nil
	default:
		return fmt.Errorf("неизвестный режим выбора умения")
	}
}

// WithResolvedSkillChoice сохраняет подтверждённый движком выбор в исходном XML.
func (d *Document) WithResolvedSkillChoice(edit SkillChoiceEdit, change SkillChoiceChange) (*Document, error) {
	updated, err := d.copyForEdit()
	if err != nil {
		return nil, err
	}
	if err := updated.applySkillChoice(edit, change); err != nil {
		return nil, err
	}
	updated.clearCachedResults()
	return updated, nil
}

func (d *Document) applySkillChoice(edit SkillChoiceEdit, change SkillChoiceChange) error {
	if edit.Control == "groups" {
		return d.chooseGroup(edit, change)
	}
	return d.chooseSkill(edit, change)
}

func (d *Document) chooseGroup(edit SkillChoiceEdit, change SkillChoiceChange) error {
	if change.Group != edit.OptionID {
		return fmt.Errorf("движок не подтвердил выбранную группу")
	}
	if change.XML != "" {
		resolved, err := Parse([]byte(change.XML))
		if err != nil {
			return err
		}
		return d.replaceActiveSkills(resolved)
	}
	info, err := d.root.child("Build")
	if err != nil || info == nil {
		return fmt.Errorf("в XML нет раздела Build")
	}
	setMainGroup(info, change.Group)
	return nil
}

func (d *Document) chooseSkill(edit SkillChoiceEdit, change SkillChoiceChange) error {
	set, err := d.active("Skills", "SkillSet", "activeSkillSet")
	if err != nil {
		return err
	}
	group, err := indexedSkillElement(set, "Skill", change.Group)
	if err != nil {
		return err
	}
	if attr := edit.GroupAttribute(); attr != "" {
		if err := edit.validate(); err != nil {
			return err
		}
		group.set(attr, strconv.Itoa(edit.OptionID))
		return nil
	}
	if edit.Control == "skills" {
		group.set("mainActiveSkill", strconv.Itoa(change.ActiveSkill))
		return nil
	}
	gem, err := indexedSkillElement(group, "Gem", change.Gem)
	if err != nil {
		return err
	}
	return applyGemChoice(gem, edit, change)
}

func indexedSkillElement(parent *element, name string, index int) (*element, error) {
	nodes := parent.children(name)
	if index < 1 || index > len(nodes) {
		return nil, fmt.Errorf("элемент %s с номером %d отсутствует в XML", name, index)
	}
	return nodes[index-1], nil
}

func applyGemChoice(gem *element, edit SkillChoiceEdit, change SkillChoiceChange) error {
	value := strconv.Itoa(edit.OptionID)
	if edit.Control == "parts" {
		gem.set("skillPart", value)
		return nil
	}
	if change.Effect == "" {
		return fmt.Errorf("движок не вернул эффект выбранного варианта")
	}
	gem.set("statSetIndex", value)
	for _, child := range gem.children("StatSetIndex") {
		if child.attr("grantedEffect", "") == change.Effect {
			child.set("index", value)
			return nil
		}
	}
	child := newElement("StatSetIndex")
	child.set("grantedEffect", change.Effect)
	child.set("index", value)
	gem.parts = append(gem.parts, part{element: child})
	return nil
}
