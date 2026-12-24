package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
)

var slots = []string{"Weapon 1", "Weapon 2", "Weapon 1 Swap", "Weapon 2 Swap", "Weapon 1 Third", "Weapon 2 Third", "Helmet", "Body Armour", "Gloves", "Boots", "Ring 1", "Ring 2", "Ring 3", "Amulet", "Belt", "Flask 1", "Flask 2", "Charm 1", "Charm 2", "Charm 3"}
var effects = map[string]string{
	"to level of all trap skills": "TrapLevel", "to level of all minion skills": "MinionGemLevel",
	"to strength and dexterity": "Str Dex", "к силе и ловкости": "Str Dex",
	"to strength and intelligence": "Str Int", "к силе и интеллекту": "Str Int",
	"to dexterity and intelligence": "Dex Int", "к ловкости и интеллекту": "Dex Int",
	"to strength": "Str", "к силе": "Str", "to dexterity": "Dex", "к ловкости": "Dex", "to intelligence": "Int", "к интеллекту": "Int",
	"to maximum life": "LifeBonus", "к максимуму здоровья": "LifeBonus", "to maximum mana": "ManaBonus", "к максимуму маны": "ManaBonus",
	"to all attributes": "All", "ко всем характеристикам": "All", "to spirit": "SpiritBonus", "к духу": "SpiritBonus",
}
var defences = map[string]string{"armour": "Armour", "броня": "Armour", "evasion": "Evasion", "evasion rating": "Evasion", "уклонение": "Evasion", "energy shield": "EnergyShield", "энергетический щит": "EnergyShield",
	"ward": "RunicWard", "runic ward": "RunicWard", "рунический барьер": "RunicWard", "руническая защита": "RunicWard",
}
var bonus = regexp.MustCompile("^([+-][0-9]+)(%? .+)$")
var spiritHeader = regexp.MustCompile(`^(?:spirit|дух): \+?([0-9]+)(?: \((?:augmented|увеличено|повышено)\))?$`)
var defence = regexp.MustCompile("^([^:]+): ([0-9]+)(?: \\((?:augmented|увеличено|повышено)\\))?$")

type unsupportedLine struct {
	Line   string `json:"line"`
	Source string `json:"source"`
}

type equipment struct {
	affinities         []selectedAffinity
	runes              runeSockets
	shieldValue        *modifier.Modifier
	blockMods          modifier.List
	attributes         [3]int
	baseLine           int
	baseRead           bool
	level              int
	name, base, rarity string
	category, baseID   string
	definition         baseItem
	weapon             *weaponStats
	candidates         []row
	unverified         bool
	quality            float64
	local              modifier.List
	mods               modifier.List
	spiritHeader       bool
	allowed            []string
	lines              []row
	unknown            []unsupportedLine
}

func namedRarity(name string) bool {
	switch name {
	case "RARE", "UNIQUE", "РЕДКИЙ", "РЕДКАЯ", "РЕДКОЕ", "РЕДКИЕ", "УНИКАЛЬНЫЙ", "УНИКАЛЬНАЯ", "УНИКАЛЬНОЕ", "УНИКАЛЬНЫЕ":
		return true
	}
	return false
}

func (e equipment) isNamedUnique(baseID, english, russian string) bool {
	if e.unverified || e.definition.ID != baseID {
		return false
	}
	switch e.rarity {
	case "UNIQUE", "УНИКАЛЬНЫЙ", "УНИКАЛЬНАЯ", "УНИКАЛЬНОЕ", "УНИКАЛЬНЫЕ":
		return strings.EqualFold(e.name, english) || strings.EqualFold(e.name, russian)
	}
	return false
}

func requiredAmount(value string) int {
	amount, _, _ := strings.Cut(strings.TrimSpace(value), " ")
	n, _ := strconv.Atoi(amount)
	return n
}

func (e *equipment) metadata(line string) bool {
	prefix, value, ok := strings.Cut(line, ":")
	if !ok {
		return false
	}
	switch prefix {
	case "rarity", "редкость":
		e.rarity = strings.ToUpper(strings.TrimSpace(value))
	case "item class", "класс предмета":
		e.category = strings.TrimSpace(value)
	case "base id", "код базы":
		e.baseID = strings.TrimSpace(value)
	case "quality", "качество":
		if n, ok := parseNumber(strings.TrimSpace(value)); ok && n >= 0 && n <= 100 {
			e.quality = n
		} else if p := qualityLine.FindStringSubmatch(strings.TrimSpace(value)); p != nil {
			e.quality, _ = parseNumber(p[1])
		}
	case "str", "strength", "сила", "dex", "dexterity", "ловкость", "int", "intelligence", "интеллект":
		i := attributeNames[prefix]
		e.attributes[i] = max(e.attributes[i], requiredAmount(value))
	case "level", "levelreq", "уровень":
		e.level = max(e.level, requiredAmount(value))
	case "rune sockets", "гнёзда рун":
		e.runes.readCount(value)
	case "rune", "руна":
		e.runes.selected = append(e.runes.selected, strings.TrimSpace(line[strings.Index(line, ":")+1:]))
	case "imported rune effects", "свойства установленных рун":
		e.runes.locked = true
	case "unique id", "implicits", "item level", "уровень предмета", "requirements", "требования", "sockets", "гнёзда":
	default:
		return false
	}
	return true
}

func (c *Calculator) parseItem(raw string) equipment {
	if e, ok := c.preparedItems[raw]; ok {
		return e
	}
	e := equipment{rarity: "NORMAL", allowed: slots}
	// В экспортированном предмете свойства рун уже перечислены отдельно.
	// Не извлекаем их второй раз из названий гнёзд.
	e.runes.locked = strings.Contains(raw, "{enchant}{rune}")
	for i, v := range strings.Split(raw, "\n") {
		line := strings.TrimSpace(v)
		if line == "" || strings.Trim(line, "-") == "" {
			continue
		}
		e.lines = append(e.lines, row{"text": line, "size": 14})
		normalized := strings.ToLower(line)
		if e.runes.locked && strings.HasPrefix(normalized, "rune:") {
			continue
		}
		normalized = strings.TrimSpace(strings.TrimPrefix(normalized, "{enchant}{rune}"))
		wasBase := e.baseRead
		e.readLine(line, normalized, fmt.Sprintf("line.%d", i+1))
		if e.name != "" && (e.baseLine == 0 || e.baseRead != wasBase) {
			e.baseLine = i + 1
		}
	}
	c.identify(&e)
	e.readAffinities()
	e.prepareRunes()
	e.flaskProperties()
	e.applyDefence()
	e.applyShield()
	e.globalBonuses()
	e.applyWeapon()
	e.attackBonuses()
	e.addSpirit()
	return e
}

func (e *equipment) readLine(line, normalized, source string) {
	if e.metadata(normalized) || e.readShield(normalized, source) || e.readSpirit(normalized, source) || e.localProperty(normalized, source) {
		return
	}
	if mods := parseProperty(normalized, source, false); len(mods) > 0 {
		e.addProperties(line, mods)
		return
	}
	e.describe(line, source)
}

func (e *equipment) addProperties(line string, mods modifier.List) {
	// Итоговый показатель в заголовке предмета учитывается ровно один раз.
	first := mods[0]
	if strings.Contains(line, ":") && e.mods.Resolve(first.Stat, nil).Known {
		e.unknown = append(e.unknown, unsupportedLine{Line: line, Source: first.Source})
		return
	}
	e.mods = append(e.mods, mods...)
}

func (e *equipment) describe(line, source string) {
	if e.name == "" {
		e.name = line
		e.base = line
		return
	}
	if !e.baseRead && namedRarity(e.rarity) && !strings.ContainsAny(line, "+%:0123456789") {
		e.baseRead = true
		e.base = line
		return
	}
	e.unknown = append(e.unknown, unsupportedLine{Line: line, Source: source})
}

func (e equipment) summary(item build.Item) row {
	r := row{"name": e.name, "base": e.base, "rarity": e.rarity, "raw": item.Raw, "unsupported": e.unknown}
	r["baseId"], r["verified"], r["quality"] = e.baseID, !e.unverified, e.quality
	r["requirements"], r["requiredLevel"] = e.requires(), e.level
	if e.unverified && e.baseLine > 0 && len(e.candidates) == 0 {
		r["baseLine"] = e.baseLine
		r["insertBase"] = namedRarity(e.rarity) && !e.baseRead
	}
	if len(e.candidates) > 1 {
		r["candidates"] = e.candidates
	}
	if e.weapon != nil {
		r["weapon"] = e.weapon
	}
	if e.definition.ID != "" {
		r["definition"] = e.definition.entry()
	}
	if stats := e.defenceValues(); len(stats) > 0 {
		r["defenceValues"] = stats
	}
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
	if err := c.checkSlot(ctx, m, slot, parsed); err != nil {
		return err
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
	valid := c.checkPreview(ctx, doc, q.Slot, &e)
	result := row{"source": source, "item": e.summary(item), "lines": e.lines, "slots": e.allowed, "compatible": valid}
	if e.runes.limit > 0 || e.runes.invalid != "" {
		result["item"].(row)["runes"] = e.runes.choices()
	}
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
	// Для неактивной руки сравниваем две копии именно с её набором.
	if strings.HasPrefix(q.Slot, "Weapon ") {
		set := slotSet(q.Slot)
		selected, err := doc.Edited(build.Edit{Selection: &build.SelectionEdit{WeaponSet: set}}, c.data)
		if err != nil {
			return nil, err
		}
		doc = selected
	}
	change := build.EquipmentEdit{Slot: q.Slot, Raw: q.Raw, ItemID: int(q.ItemID)}
	after, err := c.equip(ctx, doc, change)
	if err != nil {
		return nil, err
	}
	delta, err := c.Compare(ctx, doc, after)
	if err != nil {
		return nil, err
	}
	return row{"revision": 0, "rows": comparisonRows(delta.Before.Stats, delta.After.Stats), "warnings": messages(delta.After.Issues)}, nil
}

// Отсутствие результата отличается от нулевого урона. При появлении или
// исчезновении расчёта показываем только известную сторону без выдуманной дельты.
func comparisonRows(before, after map[string]float64) []row {
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range after {
		keys[k] = true
	}
	labels := map[string]string{}
	for _, v := range hoverStats {
		labels[v.key] = v.label
	}
	rows := []row{}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		a, was := before[key]
		b, now := after[key]
		if was == now && a == b {
			continue
		}
		label := labels[key]
		if label == "" {
			label = key
		}
		v := row{"id": key, "label": label}
		if was {
			v["beforeValue"] = a
			v["beforeText"] = fmt.Sprintf("%.8g", a)
		}
		if now {
			v["afterValue"] = b
			v["afterText"] = fmt.Sprintf("%.8g", b)
		}
		if was && now {
			v["changeText"] = fmt.Sprintf("%+.6g", b-a)
		}
		rows = append(rows, v)
	}
	return rows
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

func (e *equipment) readSpirit(line, source string) bool {
	p := spiritHeader.FindStringSubmatch(line)
	if p == nil || e.spiritHeader {
		return false
	}
	n, ok := parseNumber(p[1])
	if !ok {
		return false
	}
	e.spiritHeader = true
	e.mods.Add("SpiritBonus", modifier.Base, n, source)
	return true
}

func (e *equipment) addSpirit() {
	base := resource.Sceptre(e.base)
	if base == 0 && !e.spiritHeader {
		return
	}
	// Местный процент скипетра меняет только его собственный дух.
	amount := e.mods.Resolve("Spirit", nil)
	e.mods = slices.DeleteFunc(e.mods, func(m modifier.Modifier) bool { return m.Stat == "Spirit" })
	if !e.spiritHeader {
		e.mods.Add("SpiritBonus", modifier.Base, amount.Apply(base, modifier.Floor), "base")
	}
}
