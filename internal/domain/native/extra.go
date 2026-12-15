package native

import (
	"fmt"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// И подсказка, и итоговый расчёт используют одинаковый набор правил.
func (n *Node) effects(flags Conditions) modifier.List {
	lines := n.Lines
	mods := n.clientEffects(flags)
	mods = append(mods, n.additional()...)
	mods = append(mods, n.choiceEffects(flags)...)
	mods = append(mods, n.protection(flags)...)
	if flags["dagger"] || flags["hasShades"] || n.Position == 15622 || n.ID == "AscendancyShadow2Notable7" {
		mods = append(mods, n.blades(flags["dagger"])...)
	}
	if flags["linkedHazard"] || n.Position == 52001 || n.Position == 38263 {
		mods = append(mods, n.hazards()...)
	}
	n.Lines = lines
	return mods
}

// Обогащаем только расчётную копию. Снимки лиги хранят исходные строки
// и числа GGG, поэтому смена формулы не выглядит как правка дерева.
func (n *Node) additional() modifier.List {
	var result modifier.List
	if n.Unknown == 0 {
		return nil
	}
	source := fmt.Sprintf("tree.%d", n.Position)
	for _, line := range n.Lines {
		mods := modifier.Additional(strings.ReplaceAll(line, "\n", " "), source)
		if len(mods) == 0 {
			continue
		}
		result = append(result, mods...)
		n.Unknown--
		if n.Unknown == 0 {
			break
		}
	}
	return result
}

// Разделяем прибавку к базовому значению и его процентное увеличение.
func bonusKey(m modifier.Modifier) string {
	name := strings.ToLower(m.Stat[:1]) + m.Stat[1:]
	if m.Kind == modifier.Increase {
		return name + "Pct"
	}
	if m.Kind == modifier.More {
		return name + "More"
	}
	return name
}
