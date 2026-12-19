package engine

import (
	"slices"
	"strings"
	"unicode"
)

var slotHints = map[string][]string{
	"rings": {"Ring 1", "Ring 2"}, "кольца": {"Ring 1", "Ring 2"},
	"amulets": {"Amulet"}, "амулеты": {"Amulet"},
	"belts": {"Belt"}, "пояса": {"Belt"},
	"helmets": {"Helmet"}, "шлемы": {"Helmet"},
	"body armours": {"Body Armour"}, "нательные доспехи": {"Body Armour"},
	"gloves": {"Gloves"}, "перчатки": {"Gloves"},
	"boots": {"Boots"}, "обувь": {"Boots"}, "сапоги": {"Boots"},
	"shields": {"Weapon 2", "Weapon 2 Swap"}, "щиты": {"Weapon 2", "Weapon 2 Swap"},
	"quivers": {"Weapon 2", "Weapon 2 Swap"}, "колчаны": {"Weapon 2", "Weapon 2 Swap"},
	"jewels": {"Jewel"}, "самоцветы": {"Jewel"},
	"charms": {"Charm 1", "Charm 2", "Charm 3"}, "обереги": {"Charm 1", "Charm 2", "Charm 3"},
	"life flasks": {"Flask 1"}, "флаконы жизни": {"Flask 1"}, "mana flasks": {"Flask 2"}, "флаконы маны": {"Flask 2"},
}

func (e equipment) categoryIs(path string, names ...string) bool {
	if e.definition.ID != "" {
		return strings.Contains(e.definition.ID, path)
	}
	return slices.Contains(names, e.category)
}

func hintSlots(category string) []string {
	switch category {
	case "bows", "луки", "crossbows", "самострелы", "арбалеты", "staves", "посохи", "quarterstaves", "боевые посохи", "two hand maces", "двуручные булавы":
		return []string{"Weapon 1", "Weapon 1 Swap"}
	case "foci", "фокусы", "focuses", "колчаны":
		return []string{"Weapon 2", "Weapon 2 Swap"}
	case "wands", "жезлы", "sceptres", "скипетры", "daggers", "кинжалы", "one hand maces", "одноручные булавы", "spears", "копья":
		return []string{"Weapon 1", "Weapon 2", "Weapon 1 Swap", "Weapon 2 Swap"}
	}
	return slotHints[category]
}

func words(s string) string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return " " + strings.Join(fields, " ") + " "
}

// Ищем самую длинную базу внутри магического названия. Совпадение
// отдельных букв внутри слова или части более длинной базы недостаточно.
func matchLength(base string, v baseItem) int {
	best := 0
	for _, text := range []string{v.Name, v.RU} {
		if text == "" {
			continue
		}
		name := words(text)
		if base == name {
			return 1 << 30
		}
		if strings.Contains(base, name) {
			best = max(best, len(name))
		}
	}
	return best
}

func (c *Calculator) candidates(e *equipment) []baseItem {
	if hiddenName(e.name, e.base) {
		return nil
	}
	var found []baseItem
	name := words(e.base)
	best := 1
	for _, item := range c.Items {
		if e.baseID != "" && !strings.EqualFold(item.ID, e.baseID) {
			continue
		}
		if hiddenName(item.Name, item.RU) {
			continue
		}
		n := matchLength(name, item)
		if n < best {
			continue
		}
		if n > best {
			found = nil
			best = n
		}
		found = append(found, item)
	}
	return found
}

func (c *Calculator) identify(e *equipment) {
	hints := hintSlots(e.category)
	matches := c.candidates(e)
	if len(matches) == 0 {
		e.unverified = true
		e.allowed = unknownSlots(*e, hints)
		return
	}
	if len(matches) > 1 && len(hints) > 0 {
		matches = slices.DeleteFunc(matches, func(item baseItem) bool {
			return !slices.ContainsFunc(item.Slots, func(slot string) bool { return slices.Contains(hints, slot) })
		})
		if len(matches) == 0 {
			e.unverified = true
			e.allowed = nil
			return
		}
	}
	first := matches[0]
	for _, v := range matches {
		e.candidates = append(e.candidates, v.entry())
	}
	e.allowed = withSwap(first.Slots)
	if len(hints) > 0 {
		e.allowed = slices.DeleteFunc(e.allowed, func(slot string) bool { return !slices.Contains(hints, slot) })
	}
	if len(matches) > 1 {
		e.unverified = true
		if !equivalent(matches) {
			e.allowed = nil
			return
		}
	} else {
		e.baseID = first.ID
	}
	e.base = first.Name
	e.definition = first
}

func unknownSlots(e equipment, hints []string) []string {
	if e.baseID != "" || hiddenName(e.name, e.base) {
		return nil
	}
	name := words(e.base)
	if strings.Contains(name, " ring ") || strings.Contains(name, " кольцо ") {
		if len(hints) > 0 && !slices.Contains(hints, "Ring 1") {
			return nil
		}
		return slices.Clone(slotHints["rings"])
	}
	if len(hints) > 0 {
		return slices.Clone(hints)
	}
	return slots
}

func equivalent(items []baseItem) bool {
	first := items[0]
	for _, v := range items[1:] {
		if first.RunicWard != v.RunicWard || first.Block != v.Block || first.Defence != v.Defence || first.Requires != v.Requires || first.Weapon != v.Weapon || !slices.Equal(first.Slots, v.Slots) {
			return false
		}
	}
	return true
}

func withSwap(valid []string) []string {
	out := slices.Clone(valid)
	for _, slot := range valid {
		if strings.HasPrefix(slot, "Weapon ") {
			out = append(out, slot+" Swap")
		}
	}
	return out
}
