package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"regexp"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resistance"
)

var flaskRegen = regexp.MustCompile(`^(?:flasks gain ([0-9]+(?:[.,][0-9]+)?) charges? per second|флаконы получают зарядов в секунду: ([0-9]+(?:[.,][0-9]+)?))$`)
var flatRegen = regexp.MustCompile("^([0-9]+(?:[.,][0-9]+)?) life regeneration per second$")
var lifeRegen = regexp.MustCompile("^(?:regenerate ([0-9]+(?:[.,][0-9]+)?)% of maximum life per second|регенерация ([0-9]+(?:[.,][0-9]+)?)% здоровья в секунду)$")

var percentage = regexp.MustCompile(`^(?:на )?([0-9]+(?:[.,][0-9]+)?)% (increased|reduced|more|less|увеличение|повышение|снижение|больше|меньше) (.+)$`)

// Распознаём только полную строку. Условные свойства требуют своего условия.
var percentages = rules.Table("equipment")
var customPercentages = rules.Table("custom")

func parseNumber(text string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64)
	return v, err == nil && v >= -1e9 && v <= 1e9
}

func parsePercentage(line, source string, custom bool) modifier.List {
	parts := percentage.FindStringSubmatch(line)
	if parts == nil {
		return nil
	}
	stat := percentages[parts[3]].Stat
	if stat == "" && custom {
		stat = customPercentages[parts[3]].Stat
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

// Формулировки stat_descriptions.csd (27615557). В названии UniquePoisonOnCrit1
// сохранилось старое условие. Фактический параметр — poison_on_ambushing_hit.
var fixedEquipment = map[string]string{
	"damage taken recouped as life is also recouped as energy shield": "LifeRecoupAlsoEnergyShield",
	"восполняемый в виде здоровья получаемый урон также восполняется в виде энергетического щита": "LifeRecoupAlsoEnergyShield",
	"life leech effects are not removed when unreserved life is filled":                        "RetainLifeLeech",
	"ambushing hits inflict poison":                                                            "AmbushPoison",
	"every 4 seconds, recover 4 life for every 0.5 life recovery per second from regeneration": "PeriodicLifeFromRegen",
}

func parseProperty(line, source string, custom bool) modifier.List {
	line = trimImplicit(line)
	if line == "you cannot be chilled or frozen" || line == "не может быть охлажден или заморожен" || line == "не может быть охлаждён или заморожен" {
		return flatProperty("FreezeImmune ChillImmune", "1", source)
	}
	if p := flaskRegen.FindStringSubmatch(line); p != nil {
		return flatProperty("LifeFlaskRegen ManaFlaskRegen", p[1]+p[2], source)
	}
	if stat := fixedEquipment[line]; stat != "" {
		return modifier.List{{Stat: stat, Kind: modifier.Base, Value: 1, Source: source}}
	}
	if mods := shadeProperty(line, source); len(mods) > 0 {
		return mods
	}
	if mods := blockProperty(line, source); len(mods) > 0 {
		return mods
	}
	if mods := modifier.Additional(line, source); len(mods) > 0 {
		return mods
	}
	if p := flatRegen.FindStringSubmatch(line); p != nil {
		return flatProperty("LifeRegenRate", p[1], source)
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
		key := strings.TrimSpace(p[2])
		if stat := spellLevelProperty(key); stat != "" {
			return flatProperty(stat, p[1], source)
		}
		return flatProperty(effects[key], p[1], source)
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
