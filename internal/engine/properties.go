package engine

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resistance"
)

var lifeRegen = regexp.MustCompile("^(?:regenerate ([0-9]+(?:[.,][0-9]+)?)% of maximum life per second|регенерация ([0-9]+(?:[.,][0-9]+)?)% здоровья в секунду)$")

var percentage = regexp.MustCompile(`^(?:на )?([0-9]+(?:[.,][0-9]+)?)% (increased|reduced|more|less|увеличение|повышение|снижение|больше|меньше) (.+)$`)

// Распознаём только полную строку. Условные свойства требуют своего условия.
var percentages = map[string]string{
	"maximum life": "Life", "максимума здоровья": "Life",
	"maximum mana": "Mana", "максимума маны": "Mana",
	"spirit": "Spirit", "духа": "Spirit",
	"damage": "Damage", "урона": "Damage",
	"spell damage": "Damage.spell", "урона от чар": "Damage.spell",
	"projectile damage": "Damage.projectile", "урона от снарядов": "Damage.projectile",
	"attack damage": "Damage.attack", "урона от атак": "Damage.attack",
	"melee damage": "Damage.melee", "урона в ближнем бою": "Damage.melee",
	"elemental damage": "Damage.elemental", "урона от стихий": "Damage.elemental",
	"cold damage": "Damage.cold", "урона от холода": "Damage.cold",
	"fire damage": "Damage.fire", "урона от огня": "Damage.fire",
	"lightning damage": "Damage.lightning", "урона от молнии": "Damage.lightning",
	"chaos damage": "Damage.chaos", "урона хаосом": "Damage.chaos",
	"critical damage bonus": "CritBonus", "бонуса критического урона": "CritBonus",
	"шанса критического удара для чар": "CritChance.spell",
	"critical spell damage bonus":      "CritBonus.spell", "critical damage bonus for attack damage": "CritBonus.attack",
	"critical hit chance for spells": "CritChance.spell", "шанса критического удара чарами": "CritChance.spell",
	"global critical hit chance": "CritChance",
	"cast speed":                 "Speed.spell", "скорости сотворения чар": "Speed.spell",
	"skill speed": "Speed", "скорости умений": "Speed",
}

// На предмете эти строки могут менять только сам предмет.
// Вручную их можно задать как общие свойства в условиях расчёта.
var customPercentages = map[string]string{
	"critical hit chance": "CritChance", "шанса критического удара": "CritChance",
	"physical damage": "Damage.physical", "физического урона": "Damage.physical",
	"attack speed": "Speed.attack", "скорости атаки": "Speed.attack",
	"armour": "Armour", "брони": "Armour",
	"evasion rating": "Evasion", "уклонения": "Evasion",
	"maximum energy shield": "EnergyShield", "максимума энергетического щита": "EnergyShield",
}

func parseNumber(text string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64)
	return v, err == nil && v >= -1e9 && v <= 1e9
}

func parsePercentage(line, source string, custom bool) modifier.List {
	parts := percentage.FindStringSubmatch(line)
	if parts == nil {
		return nil
	}
	stat := percentages[parts[3]]
	if stat == "" && custom {
		stat = customPercentages[parts[3]]
	}
	value, ok := parseNumber(parts[1])
	if !ok || stat == "" {
		return nil
	}
	kind := modifier.Increase
	switch parts[2] {
	case "reduced", "снижение":
		value = -value
	case "less", "меньше":
		kind, value = modifier.More, -value
	case "more", "больше":
		kind = modifier.More
	}
	if kind == modifier.More && (value < -100 || value > 1000) {
		return nil
	}
	return modifier.List{{Stat: stat, Kind: kind, Value: value, Source: source}}
}

func parseProperty(line, source string, custom bool) modifier.List {
	line = trimImplicit(line)
	if mods := shadeProperty(line, source); len(mods) > 0 {
		return mods
	}
	if mods := blockProperty(line, source); len(mods) > 0 {
		return mods
	}
	if mods := modifier.Additional(line, source); len(mods) > 0 {
		return mods
	}
	if p := lifeRegen.FindStringSubmatch(line); p != nil {
		return flatProperty("LifeRegenPct", p[1]+p[2], source)
	}
	if p := defence.FindStringSubmatch(line); p != nil {
		return flatProperty(defences[p[1]], p[2], source)
	}
	if p := bonus.FindStringSubmatch(line); p != nil {
		if stat := localStats[strings.TrimSpace(p[2])]; custom && stat != "" {
			return flatProperty(stat, p[1], source)
		}
		if strings.HasPrefix(p[2], "%") {
			value, ok := parseNumber(p[1])
			if !ok {
				return nil
			}
			return resistance.Property(p[2], value, source)
		}
		return flatProperty(effects[strings.TrimSpace(p[2])], p[1], source)
	}
	return parsePercentage(line, source, custom)
}

func flatProperty(stat, number, source string) modifier.List {
	value, ok := parseNumber(number)
	if !ok || stat == "" {
		return nil
	}
	stats := strings.Fields(stat)
	if stat == "All" {
		stats = []string{"Str", "Dex", "Int"}
	}
	var list modifier.List
	for _, name := range stats {
		list.Add(name, modifier.Base, value, source)
	}
	return list
}
