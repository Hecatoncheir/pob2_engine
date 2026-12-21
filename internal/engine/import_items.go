package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

type characterItem struct {
	Sockets                                                                                                   []struct{ Type string }
	GemSockets                                                                                                json.RawMessage
	BaseTypeID, ItemClass                                                                                     string
	Slot, Raw, InventoryID, BaseType, TypeLine, Name, GemSkill, Rarity                                        string
	X, Level, Quality                                                                                         int
	Properties, Requirements                                                                                  []itemField
	ImplicitMods, ExplicitMods, RuneMods, EnchantMods, FracturedMods, CraftedMods, DesecratedMods, BondedMods []string
	SocketedItems                                                                                             []characterItem
}

type itemField struct {
	Name   string
	Values [][]json.RawMessage
}

func (field itemField) text() string {
	var values []string
	for _, pair := range field.Values {
		var v string
		if len(pair) > 0 && json.Unmarshal(pair[0], &v) == nil {
			values = append(values, v)
		}
	}
	return strings.Join(values, ", ")
}

func (item characterItem) propertyNumber(keys ...string) (int, error) {
	for _, field := range item.Properties {
		if !slices.Contains(keys, strings.ToLower(field.Name)) {
			continue
		}
		parts := strings.Fields(field.text())
		if len(parts) == 0 {
			return 0, fmt.Errorf("нет значения для %s", field.Name)
		}
		return strconv.Atoi(strings.Trim(parts[0], "+%"))
	}
	return 0, nil
}

func (item characterItem) slotName() string {
	if item.Slot != "" {
		return item.Slot
	}
	switch item.InventoryID {
	case "Flask", "Charm":
		return fmt.Sprintf("%s %d", item.InventoryID, item.X+1)
	case "Weapon":
		return "Weapon 1"
	case "Offhand":
		return "Weapon 2"
	case "Weapon2":
		return "Weapon 1 Swap"
	case "Offhand2":
		return "Weapon 2 Swap"
	case "Ring":
		return "Ring 1"
	case "Ring2":
		return "Ring 2"
	case "Helm":
		return "Helmet"
	case "BodyArmour":
		return "Body Armour"
	}
	return item.InventoryID
}

func (item characterItem) runeLines() []string {
	if len(item.RuneMods) > 0 || len(item.SocketedItems) > 0 {
		return []string{"Imported rune effects: GGG"}
	}
	count := 0
	for _, socket := range item.Sockets {
		if socket.Type == "rune" {
			count++
		}
	}
	if count == 0 {
		return nil
	}
	return []string{fmt.Sprintf("Rune sockets: %d", count)}
}

func (item characterItem) rawText() string {
	if item.Raw != "" {
		return item.Raw
	}
	base := item.BaseType
	if base == "" {
		base = item.TypeLine
	}
	if strings.TrimSpace(base) == "" {
		return ""
	}
	lines := []string{base}
	if item.Name != "" && item.Name != base {
		rarity := "RARE"
		if strings.EqualFold(item.Rarity, "unique") {
			rarity = "UNIQUE"
		}
		lines = []string{"Rarity: " + rarity, item.Name, base}
	}
	if item.BaseTypeID != "" {
		lines = append(lines, "Base ID: "+item.BaseTypeID)
	}
	if item.ItemClass != "" {
		lines = append(lines, "Item Class: "+item.ItemClass)
	}
	for _, field := range item.Properties {
		lines = append(lines, field.Name+": "+field.text())
	}
	for _, field := range item.Requirements {
		key := strings.ToLower(strings.TrimSpace(field.Name))
		if _, ok := attributeNames[key]; ok || key == "level" || key == "уровень" {
			lines = append(lines, strings.TrimSpace(field.Name)+": "+field.text())
		}
	}
	lines = append(lines, item.runeLines()...)
	for _, mods := range [][]string{item.ImplicitMods, item.EnchantMods, item.RuneMods, item.FracturedMods, item.ExplicitMods, item.CraftedMods, item.DesecratedMods} {
		lines = append(lines, mods...)
	}
	return strings.Join(lines, "\n")
}

// Проверяем требования на итоговом комплекте. От порядка предметов в ответе GGG результат не зависит.
func (c *Calculator) importEquipment(ctx context.Context, d *build.Document, items []characterItem, p *CharacterPreview) (*build.Document, error) {
	seen := map[string]bool{}
	for i, it := range items {
		slot, raw := it.slotName(), it.rawText()
		if raw == "" || !slices.Contains(slots, slot) || seen[slot] {
			return nil, fmt.Errorf("equipment[%d] — проверьте текст и слот %q", i, slot)
		}
		seen[slot] = true
		if len(it.BondedMods) > 0 || (len(it.SocketedItems) > 0 && len(it.RuneMods) == 0) {
			p.Skipped = append(p.Skipped, "Дополнительные свойства гнёзд требуют проверки в "+slot)
		}
		var err error
		d, err = d.Edited(build.Edit{Equipment: &build.EquipmentEdit{Slot: slot, Raw: raw}}, c.data)
		if err != nil {
			return nil, err
		}
	}
	for _, it := range items {
		if err := c.ValidateEquipment(ctx, d, it.slotName()); err != nil {
			return nil, fmt.Errorf("%s — %w", it.slotName(), err)
		}
	}
	return d, nil
}

func (c *Calculator) characterGem(item characterItem) (gem, error) {
	for _, name := range []string{item.BaseType, item.TypeLine, item.GemSkill, item.Name} {
		if name == "" {
			continue
		}
		found, err := c.lookupCharacterGem(name)
		if err != nil {
			return gem{}, err
		}
		if found.ID != "" {
			return found, nil
		}
	}
	return gem{}, fmt.Errorf("камень %q отсутствует в каталоге клиента", item.TypeLine)
}

func (c *Calculator) lookupCharacterGem(name string) (gem, error) {
	var found gem
	var unavailable string
	for _, g := range c.Gems {
		if !strings.EqualFold(name, g.Name) && !strings.EqualFold(name, g.RU) && name != g.ID {
			continue
		}
		if reason := gamedata.UnobtainableReason(g.ID); reason != "" {
			unavailable = reason
			continue
		}
		if g.unavailable() {
			continue
		}
		if found.ID != "" && found.ID != g.ID {
			return gem{}, fmt.Errorf("неоднозначное имя камня %q", name)
		}
		found = g
	}
	if found.ID == "" && unavailable != "" {
		return gem{}, fmt.Errorf("%s", unavailable)
	}
	return found, nil
}

func (item characterItem) gemInput(g gem) (build.SkillGroupGem, error) {
	level, err := item.propertyNumber("level", "уровень")
	if err != nil {
		return build.SkillGroupGem{}, err
	}
	if level == 0 {
		level = item.Level
	}
	if level == 0 && len(g.Levels) == 1 {
		level = g.Levels[0]
	}
	quality, err := item.propertyNumber("quality", "качество")
	if err != nil {
		return build.SkillGroupGem{}, err
	}
	if quality == 0 {
		quality = item.Quality
	}
	if !slices.Contains(g.Levels, level) || quality < 0 || quality > 100 {
		return build.SkillGroupGem{}, fmt.Errorf("%s — проверьте уровень и качество", g.Name)
	}
	return build.SkillGroupGem{ID: g.ID, Level: level, Quality: quality}, nil
}

func (c *Calculator) characterGroup(item characterItem) (build.SkillGroupEdit, error) {
	var group build.SkillGroupEdit
	if len(item.SocketedItems) > 11 {
		return group, fmt.Errorf("слишком много вложенных камней")
	}
	for i, v := range append([]characterItem{item}, item.SocketedItems...) {
		g, err := c.characterGem(v)
		if err != nil {
			return group, err
		}
		if i == 0 {
			if g.Support {
				return group, fmt.Errorf("%s — группа начинается с поддержки", g.Name)
			}
			group.Label = &g.Name
		}
		if i > 0 && len(v.SocketedItems) != 0 {
			return group, fmt.Errorf("у камня %s есть вложенная группа", g.Name)
		}
		input, err := v.gemInput(g)
		if err != nil {
			return group, err
		}
		group.Gems = append(group.Gems, input)
	}
	return group, nil
}

func (item characterItem) socketCount() (*int, error) {
	if len(item.GemSockets) == 0 || string(item.GemSockets) == "null" {
		return nil, nil
	}
	var markers []string
	if json.Unmarshal(item.GemSockets, &markers) != nil || len(markers) > 11 || slices.ContainsFunc(markers, func(v string) bool { return v != "W" }) {
		return nil, fmt.Errorf("неизвестный формат gemSockets, число ячеек не задано")
	}
	n := len(markers)
	return &n, nil
}

func (p *CharacterPreview) importedSockets(item characterItem, index int) (*int, bool) {
	sockets, err := item.socketCount()
	if err != nil {
		p.Skipped = append(p.Skipped, fmt.Sprintf("skills[%d] — %v", index, err))
	}
	if sockets != nil && len(item.SocketedItems) > *sockets {
		p.Skipped = append(p.Skipped, fmt.Sprintf("Группа skills[%d] пропущена — вложенных камней больше, чем открытых ячеек", index))
		return nil, false
	}
	return sockets, true
}

func (c *Calculator) importSkills(ctx context.Context, d *build.Document, skills []characterItem, p *CharacterPreview) (*build.Document, error) {
	for i, v := range skills {
		group, err := c.characterGroup(v)
		if err != nil {
			p.Skipped = append(p.Skipped, fmt.Sprintf("Группа skills[%d] пропущена — %v", i, err))
			continue
		}
		sockets, valid := p.importedSockets(v, i)
		if !valid {
			continue
		}
		d, err = c.resolveGroup(ctx, d, group, sockets)
		if err != nil {
			return nil, fmt.Errorf("skills[%d] — %w", i, err)
		}
	}
	return d, ctx.Err()
}
