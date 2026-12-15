package native

import (
	"regexp"
	"slices"
)

// Выбор из нескольких умений — одно свойство дерева. Строки с описанием
// эффектов и требованиями срабатывания этим правилом не обрабатываются.
var grantedSkill = regexp.MustCompile(`^(?:• )?Grants Skill: <underline>\{([^{}]+)\}$`)

func (n *Node) readGrants() {
	for _, line := range n.Lines {
		match := grantedSkill.FindStringSubmatch(line)
		if match != nil && !slices.Contains(n.Granted, match[1]) {
			n.Granted = append(n.Granted, match[1])
		}
	}
	if len(n.Granted) == 0 || n.Unknown == 0 {
		return
	}
	// Специальные правила уже учитывают выдачу одновременно с умением.
	switch n.Granted[0] {
	case "Life Remnants", "Virtuous Barrier", "Scapegoat", "Into The Shadows":
		return
	case "Dart Traps", "Leylines":
		// Если часть свойств уже разобрана, не учитываем выдачу повторно.
		return
	}
	n.Unknown--
}
