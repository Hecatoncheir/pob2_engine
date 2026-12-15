package build

import (
	"fmt"
	"strconv"
	"strings"
)

// LeagueEdit описывает только проверенные соответствия. Старый документ не меняется.
type LeagueEdit struct {
	Tree, Revision    string
	Class, Ascendancy int
	Nodes             map[int]int
	Names             map[string]string
}

func (d *Document) DataRevision() string {
	info, _ := d.root.child("Build")
	return info.attr("dataRevision", "")
}

func (d *Document) WithLeague(change LeagueEdit) (*Document, error) {
	dst, err := d.copyForEdit()
	if err != nil {
		return nil, err
	}
	tree, _ := dst.root.child("Tree")
	skills, _ := dst.root.child("Skills")
	if tree == nil || skills == nil || len(tree.children("Spec")) != 1 || len(skills.children("SkillSet")) != 1 || dst.progression != "" {
		return nil, fmt.Errorf("перенос нескольких деревьев, наборов камней или этапов прокачки требует отдельной проверки")
	}
	spec := tree.children("Spec")[0]
	if spec.attr("masteryEffects", "") != "" || spec.attr("secondaryAscendClassId", "0") != "0" {
		return nil, fmt.Errorf("сборка содержит дополнительные ссылки на дерево")
	}
	if err = change.updateSpec(spec); err != nil {
		return nil, err
	}
	info, _ := dst.root.child("Build")
	info.set("dataRevision", change.Revision)
	change.renameGems(skills.children("SkillSet")[0])
	dst.clearCachedResults()
	return dst, nil
}

func (e LeagueEdit) renameGems(set *element) {
	for _, group := range set.children("Skill") {
		for _, gem := range group.children("Gem") {
			if name := e.Names[gem.attr("gemId", "")]; name != "" {
				gem.set("nameSpec", name)
			}
		}
	}
}

func (e LeagueEdit) updateSpec(spec *element) error {
	spec.set("treeVersion", e.Tree)
	spec.set("classId", strconv.Itoa(e.Class))
	spec.set("classInternalId", strconv.Itoa(e.Class))
	spec.set("ascendClassId", strconv.Itoa(e.Ascendancy))
	spec.set("ascendancyInternalId", strconv.Itoa(e.Ascendancy))
	if err := e.remap(spec, "nodes"); err != nil {
		return err
	}
	return e.children(spec)
}

func (e LeagueEdit) children(parent *element) error {
	for _, part := range parent.parts {
		if part.element == nil {
			continue
		}
		if err := e.branch(part.element); err != nil {
			return err
		}
	}
	return nil
}

func (e LeagueEdit) branch(n *element) error {
	switch n.name.Local {
	case "WeaponSet1", "WeaponSet2", "WeaponSet3":
		return e.remap(n, "nodes")
	case "URL":
		if strings.TrimSpace(n.content()) != "" {
			return fmt.Errorf("дерево содержит внешнюю ссылку со старыми позициями")
		}
	case "Overrides", "Sockets":
		return e.children(n)
	case "AttributeOverride":
		for _, field := range attributeFields {
			if err := e.remap(n, field.name); err != nil {
				return err
			}
		}
	case "Socket":
		return e.remap(n, "nodeId")
	default:
		return fmt.Errorf("неизвестное поле дерева %s", n.name.Local)
	}
	return nil
}

func (e LeagueEdit) remap(n *element, key string) error {
	if n.attr(key, "") == "" {
		return nil
	}
	ids, err := parsePassiveNodes(n.attr(key, ""))
	if err != nil {
		return err
	}
	for i, id := range ids {
		if e.Nodes[id] == 0 {
			return fmt.Errorf("нет однозначного соответствия для позиции %d", id)
		}
		ids[i] = e.Nodes[id]
	}
	n.set(key, formatPassiveNodes(ids))
	return nil
}
