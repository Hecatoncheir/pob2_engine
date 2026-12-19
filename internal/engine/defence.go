package engine

import (
	"regexp"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

var qualityLine = regexp.MustCompile(`^\+?([0-9]+)%`)
var localStats = map[string]string{
	"to armour": "Armour", "к броне": "Armour",
	"to evasion rating": "Evasion", "к уклонению": "Evasion",
	"to maximum energy shield": "EnergyShield", "к максимуму энергетического щита": "EnergyShield",
}
var localPercentages = map[string][]string{
	"armour": {"Armour"}, "брони": {"Armour"},
	"evasion rating": {"Evasion"}, "уклонения": {"Evasion"},
	"energy shield": {"EnergyShield"}, "энергетического щита": {"EnergyShield"},
	"armour and evasion rating": {"Armour", "Evasion"}, "брони и уклонения": {"Armour", "Evasion"},
	"armour and energy shield": {"Armour", "EnergyShield"}, "брони и энергетического щита": {"Armour", "EnergyShield"},
	"evasion and energy shield": {"Evasion", "EnergyShield"}, "evasion rating and energy shield": {"Evasion", "EnergyShield"}, "уклонения и энергетического щита": {"Evasion", "EnergyShield"},
}

var pairedDefence = regexp.MustCompile(`^\+([0-9]+) (to armour|to evasion rating) and \+([0-9]+) (to evasion rating|to maximum energy shield)$`)

func (e *equipment) localProperty(line, source string) bool {
	line = trimImplicit(line)
	if p := pairedDefence.FindStringSubmatch(line); p != nil && p[2] != p[4] {
		a, b := flatProperty(localStats[p[2]], p[1], source), flatProperty(localStats[p[4]], p[3], source)
		if len(a) == 0 || len(b) == 0 {
			return false
		}
		e.local = append(e.local, a...)
		e.local = append(e.local, b...)
		return true
	}
	if p := bonus.FindStringSubmatch(line); p != nil {
		stats := flatProperty(localStats[strings.TrimSpace(p[2])], p[1], source)
		e.local = append(e.local, stats...)
		return len(stats) > 0
	}
	p := percentage.FindStringSubmatch(line)
	if p == nil || !positiveIncrease(p[2]) {
		return false
	}
	n, ok := parseNumber(p[1])
	if !ok {
		return false
	}
	for _, key := range localPercentages[p[3]] {
		e.local.Add(key, modifier.Increase, n, source)
	}
	return len(localPercentages[p[3]]) > 0
}

func positiveIncrease(s string) bool {
	return s == "increased" || s == "увеличение" || s == "повышение"
}

// Показатель из заголовка игры уже включает локальные свойства и качество.
func (e *equipment) applyDefence() {
	if e.definition.RunicWard > 0 && !e.mods.Resolve("RunicWard", nil).Known {
		e.mods.Add("RunicWard", modifier.Base, e.definition.RunicWard, "base")
	}
	if e.accessory() {
		e.mods = append(e.mods, e.local...)
		return
	}
	for i, key := range []string{"Armour", "Evasion", "EnergyShield"} {
		if e.mods.Resolve(key, nil).Known {
			continue
		}
		base := e.definition.Defence[i]
		local := e.local.Resolve(key, nil)
		if base == 0 && !local.Known {
			continue
		}
		if base == 0 && local.Base == 0 {
			e.unknown = append(e.unknown, unsupportedLine{"Нет исходного значения защиты для " + key, "base"})
			continue
		}
		local.MoreFactor *= (100 + e.quality) / 100
		e.mods.Add(key, modifier.Base, local.Apply(base, modifier.Floor), "base")
	}
}
