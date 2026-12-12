package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

var slots = []string{"Weapon 1", "Weapon 2", "Weapon 1 Swap", "Weapon 2 Swap", "Helmet", "Body Armour", "Gloves", "Boots", "Ring 1", "Ring 2", "Amulet", "Belt", "Flask 1", "Flask 2", "Charm 1", "Charm 2", "Charm 3"}
var effects = map[string]string{
	"to strength": "Str", "к силе": "Str", "to dexterity": "Dex", "к ловкости": "Dex", "to intelligence": "Int", "к интеллекту": "Int",
	"to maximum life": "LifeBonus", "к максимуму здоровья": "LifeBonus", "to maximum mana": "ManaBonus", "к максимуму маны": "ManaBonus",
	"% to fire resistance": "FireResist", "% к сопротивлению огню": "FireResist", "% to cold resistance": "ColdResist", "% к сопротивлению холоду": "ColdResist",
	"% to lightning resistance": "LightningResist", "% к сопротивлению молнии": "LightningResist", "% to chaos resistance": "ChaosResist", "% к сопротивлению хаосу": "ChaosResist",
	"to all attributes": "All", "ко всем характеристикам": "All", "to spirit": "SpiritBonus", "к духу": "SpiritBonus",
}
var defences = map[string]string{"armour": "Armour", "броня": "Armour", "evasion rating": "Evasion", "уклонение": "Evasion", "energy shield": "EnergyShield", "энергетический щит": "EnergyShield"}
var bonus = regexp.MustCompile("^([+-][0-9]+)(%? .+)$")
var defence = regexp.MustCompile("^([^:]+): ([0-9]+)(?: \\((?:augmented|увеличено|повышено)\\))?$")

type equipment struct {
	name, base, rarity string
	values             map[string]float64
	allowed            []string
	lines, unknown     []row
}

func (e *equipment) parseValue(line string) bool {
	line = strings.TrimSuffix(strings.TrimSuffix(line, " (implicit)"), " (собственное)")
	if parts := defence.FindStringSubmatch(line); parts != nil && defences[parts[1]] != "" {
		v, err := strconv.ParseFloat(parts[2], 64)
		if err != nil {
			return false
		}
		e.values[defences[parts[1]]] = v
		return true
	}
	parts := bonus.FindStringSubmatch(line)
	if parts == nil {
		return false
	}
	key := effects[strings.TrimSpace(parts[2])]
	v, err := strconv.ParseFloat(parts[1], 64)
	if key == "" || err != nil {
		return false
	}
	e.addBonus(key, v)
	return true
}

func (e *equipment) addBonus(key string, v float64) {
	if key == "All" {
		for _, k := range []string{"Str", "Dex", "Int"} {
			e.values[k] += v
		}
	} else {
		e.values[key] += v
	}
}

func (e *equipment) metadata(line string) bool {
	prefix, value, ok := strings.Cut(line, ":")
	if !ok {
		return false
	}
	switch prefix {
	case "rarity", "редкость":
		e.rarity = strings.ToUpper(strings.TrimSpace(value))
	case "item class", "класс предмета", "item level", "уровень предмета", "quality", "качество", "requirements", "требования", "level", "уровень", "sockets", "гнёзда":
	default:
		return false
	}
	return true
}

func (c *Calculator) parseItem(raw string) equipment {
	e := equipment{rarity: "NORMAL", values: map[string]float64{}, allowed: slots}
	for _, v := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(v)
		if line == "" || strings.Trim(line, "-") == "" {
			continue
		}
		e.lines = append(e.lines, row{"text": line, "size": 14})
		normalized := strings.ToLower(line)
		if e.metadata(normalized) || e.parseValue(normalized) {
			continue
		}
		e.describe(line)
	}
	c.identify(&e)
	return e
}

func (e *equipment) describe(line string) {
	if e.name == "" {
		e.name = line
		e.base = line
		return
	}
	if e.base == e.name && slices.Contains([]string{"RARE", "UNIQUE", "РЕДКИЙ", "УНИКАЛЬНЫЙ"}, e.rarity) && !strings.ContainsAny(line, "+%:0123456789") {
		e.base = line
		return
	}
	e.unknown = append(e.unknown, row{"line": line})

}

func (c *Calculator) identify(e *equipment) {
	i := slices.IndexFunc(c.Items, func(v baseItem) bool { return v.Name == e.base || v.RU == e.base })
	if i < 0 {
		return
	}
	item := c.Items[i]
	e.allowed = slices.Clone(item.Slots)
	for _, slot := range item.Slots {
		if strings.HasPrefix(slot, "Weapon ") {
			e.allowed = append(e.allowed, slot+" Swap")
		}
	}
	for i, k := range []string{"Armour", "Evasion", "EnergyShield"} {
		if _, ok := e.values[k]; !ok {
			e.values[k] = item.Defence[i]
		}
	}
}

func (e equipment) summary(item build.Item) row {
	r := row{"name": e.name, "base": e.base, "rarity": e.rarity, "raw": item.Raw, "unsupported": e.unknown}
	if item.ID > 0 {
		r["id"] = item.ID
	}
	return r
}

func findItem(m build.Model, id int) (build.Item, error) {
	for _, item := range m.Items {
		if item.ID == id {
			return item, nil
		}
	}
	return build.Item{}, fmt.Errorf("предмет %d отсутствует", id)
}

func (c *Calculator) ValidateEquipment(ctx context.Context, doc *build.Document, slot string) error {
	if !slices.Contains(slots, slot) {
		return fmt.Errorf("неизвестный слот %q", slot)
	}
	m, err := doc.Model()
	if err != nil {
		return err
	}
	id := m.Slots[slot]
	if id == 0 {
		return ctx.Err()
	}
	item, err := findItem(m, id)
	if err != nil {
		return err
	}
	parsed := c.parseItem(item.Raw)
	if parsed.name == "" || !slices.Contains(parsed.allowed, slot) {
		return fmt.Errorf("проверьте название и слот предмета %s", slot)
	}
	for k, v := range m.Slots {
		if k != slot && v == id {
			return fmt.Errorf("этот предмет уже надет в %s", k)
		}
	}
	return ctx.Err()
}

func (c *Calculator) ReadEquipmentDetails(ctx context.Context, doc *build.Document, q build.EquipmentDetailsQuery) (json.RawMessage, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	item, err := equipmentItem(doc, q)
	if err != nil {
		return nil, err
	}
	return c.describeItem(ctx, doc, q, item)
}

func equipmentItem(doc *build.Document, q build.EquipmentDetailsQuery) (build.Item, error) {
	item := build.Item{Raw: q.Raw}
	if q.ItemID != 0 {
		m, err := doc.Model()
		if err != nil {
			return item, err
		}
		item, err = findItem(m, int(q.ItemID))
		if err != nil {
			return item, err
		}
	}
	return item, nil
}

func (c *Calculator) describeItem(ctx context.Context, doc *build.Document, q build.EquipmentDetailsQuery, item build.Item) (json.RawMessage, error) {
	e := c.parseItem(item.Raw)
	if e.name == "" {
		return nil, fmt.Errorf("вставьте полный текст предмета из игры")
	}
	valid := q.Slot == "" || slices.Contains(e.allowed, q.Slot)
	result := row{"source": source, "item": e.summary(item), "lines": e.lines, "slots": e.allowed, "compatible": valid}
	if q.Compare && valid {
		comparison, err := c.compareItem(ctx, doc, q)
		if err != nil {
			return nil, err
		}
		result["comparison"] = comparison
	}
	return json.Marshal(result)
}

func (c *Calculator) compareItem(ctx context.Context, doc *build.Document, q build.EquipmentDetailsQuery) (row, error) {
	change := build.EquipmentEdit{Slot: q.Slot, Raw: q.Raw, ItemID: int(q.ItemID)}
	after, err := c.equip(ctx, doc, change)
	if err != nil {
		return nil, err
	}
	delta, err := c.Compare(ctx, doc, after)
	if err != nil {
		return nil, err
	}
	rows := []row{}
	for _, d := range delta.Deltas {
		if d.Difference == 0 {
			continue
		}
		rows = append(rows, row{"id": d.Stat, "label": d.Stat, "beforeText": fmt.Sprint(d.Before), "afterText": fmt.Sprint(d.After), "changeText": fmt.Sprintf("%+g", d.Difference)})
	}
	return row{"revision": 0, "rows": rows, "warnings": messages(delta.After.Issues)}, nil
}

func (c *Calculator) ValidateJewel(ctx context.Context, d *build.Document, node int) error {
	m, err := d.Model()
	if err != nil {
		return err
	}
	if !c.sockets[node] || !slices.Contains(m.Nodes, node) {
		return fmt.Errorf("выберите активное гнездо самоцвета")
	}
	key := strconv.Itoa(node)
	id := m.PassiveJewels[key]
	if id == 0 {
		return ctx.Err()
	}
	it, err := findItem(m, id)
	if err != nil {
		return err
	}
	e := c.parseItem(it.Raw)
	if e.name == "" || len(c.Items) > 0 && !slices.Contains(e.allowed, "Jewel") {
		return fmt.Errorf("самоцвет не найден в каталоге клиента")
	}
	return validateJewelPosition(ctx, m, key, id)
}

func validateJewelPosition(ctx context.Context, m build.Model, key string, id int) error {
	for k, v := range m.PassiveJewels {
		if v == id && k != key {
			return fmt.Errorf("самоцвет уже установлен в другом гнезде")
		}
	}
	return ctx.Err()
}
