package engine

import (
	"slices"
	"strings"
)

// Пока база не определена, нельзя решить, меняет ли строка характеристики
// самого оружия или относится ко всем атакам персонажа.
func (e *equipment) globalBonuses() {
	if e.unverified || len(e.allowed) == 0 || e.definition.Weapon[2] > 0 || slices.Contains(e.allowed, "Weapon 1") {
		return
	}
	var skipped []unsupportedLine
	for _, line := range e.unknown {
		text := strings.ToLower(line.Line)
		mods := parsePercentage(trimImplicit(text), line.Source, true)
		if len(mods) != 1 || !globalBonus(mods[0].Stat) {
			skipped = append(skipped, line)
			continue
		}
		e.mods = append(e.mods, mods[0])
	}
	e.unknown = skipped
}

func globalBonus(stat string) bool {
	switch stat {
	case "Speed.attack", "Damage.physical", "CritChance", "EnergyShield":
		return true
	}
	return false
}

func trimImplicit(line string) string {
	return strings.TrimSuffix(strings.TrimSuffix(line, " (implicit)"), " (собственное)")
}

// У украшений и самоцветов нет собственной базы защиты. Их прибавки
// действуют на персонажа вместе с деревом, качество брони к ним неприменимо.
func (e *equipment) accessory() bool {
	if e.unverified || len(e.allowed) == 0 {
		return false
	}
	switch e.allowed[0] {
	case "Ring 1", "Ring 2", "Amulet", "Belt", "Jewel":
		return true
	}
	return false
}
