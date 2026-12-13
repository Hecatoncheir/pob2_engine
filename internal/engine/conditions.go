package engine

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type hitParam struct {
	key, name, stat, kind string
	min, max              float64
}

var hitParams = []hitParam{
	{"castSeconds", "Базовое время применения чар, с", "Seconds", modifier.Base, 0.001, 1e4},
	{"increasedDamage", "Дополнительное увеличение урона, %", "Damage", modifier.Increase, -100, 1e5},
	{"increasedSpeed", "Дополнительное увеличение скорости, %", "Speed", modifier.Increase, -99.99, 1e5},
	{"critChance", "Итоговый шанс критического удара, %", "CritChance", modifier.Base, 0, 100},
	{"critBonus", "Дополнительный критический урон, %", "CritBonus", modifier.Base, 0, 1e5},
}

func conditions() []row {
	options := []row{{"id": "areaLevel", "name": "Уровень области для штрафа сопротивлений (1–100)", "type": "integer"}}
	for _, param := range pointConditions {
		options = append(options, row{"id": param.id, "name": param.label, "type": "integer"})
	}
	for _, p := range resourceParams {
		options = append(options, row{"id": p.key, "name": p.label, "type": "integer"})
	}
	for _, p := range hitParams {
		options = append(options, row{"id": p.key, "name": p.name, "type": "float"})
	}
	return append(options,
		row{"id": "projectileSpell", "name": "Учитывать урон снарядов", "type": "check"},
		row{"id": "customMods", "name": "Дополнительные свойства", "type": "text"},
	)
}

func addTextModifiers(text, prefix string, r *calculation.Result) {
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		source := fmt.Sprintf("%s.%d", prefix, i+1)
		mods := parseProperty(strings.ToLower(line), source, true)
		if len(mods) == 0 {
			warn(r, source, "Не учтено свойство «"+line+"»")
		}
		r.Modifiers = append(r.Modifiers, mods...)
	}
}

func hitConditions(m build.Model, r *calculation.Result) string {
	addTextModifiers(m.Config["customMods"].Value, "config.customMods", r)
	addTextModifiers(m.PartyAura, "party.aura", r)
	valid := true
	for _, key := range slices.Sorted(maps.Keys(m.Config)) {
		if key == "customMods" || key == "projectileSpell" {
			continue
		}
		if !addCondition(r, key, m.Config[key].Value) {
			valid = false
		}
	}
	if !valid {
		return ""
	}
	switch m.Config["projectileSpell"].Value {
	case "", "false":
		return "spell"
	case "true":
		return "projectileSpell"
	default:
		warn(r, "config.projectileSpell", "Неизвестно, применять ли свойства снарядов.")
		return ""
	}
}

func addCondition(r *calculation.Result, key, text string) bool {
	if key == "areaLevel" || isPointCondition(key) || resourceCondition(r, key, text) {
		return true
	}
	source := "config." + key
	i := slices.IndexFunc(hitParams, func(p hitParam) bool { return p.key == key })
	if i < 0 {
		warn(r, source, "Не учтено условие «"+key+"».")
		return true
	}
	if text == "" {
		return true
	}
	p := hitParams[i]
	value, ok := parseNumber(text)
	if !ok || value < p.min || value > p.max {
		warn(r, source, "Некорректное значение параметра «"+p.name+"». Оценка попадания недоступна.")
		return false
	}
	r.Modifiers.Add(p.stat, p.kind, value, source)
	return true
}

func gemSource(group, position int, g build.Gem) string {
	return fmt.Sprintf("gem.%d.%d.%s", group, position, g.ID)
}

func warnQuality(r *calculation.Result, g build.Gem, source string) {
	if g.Quality != 0 {
		warn(r, source+".quality", fmt.Sprintf("Качество камня %s не учтено.", g.ID))
	}
}

func (c *Calculator) addSupports(r *calculation.Result, index int, supports []build.Gem) {
	used := false
	for i, g := range supports {
		if !g.Enabled {
			continue
		}
		source := gemSource(index, i+2, g)
		warnQuality(r, g, source)
		speed, ok := c.speed[g.ID]
		switch {
		case !ok:
			warn(r, source, "В оценке урона не учтён эффект поддержки "+g.ID+".")
		case used:
			warn(r, source, "Повторная поддержка скорости сотворения чар не учтена.")
		default:
			r.Modifiers.Add("Speed.spell", modifier.Increase, speed, source)
			used = true
		}
	}
}

func addGemDamage(r *calculation.Result, damage []any, source string) string {
	element := damage[0].(string)
	lo, hi := damage[1].(float64), damage[2].(float64)
	r.Modifiers.Add("DamageMin."+element, modifier.Base, lo, source)
	r.Modifiers.Add("DamageMax."+element, modifier.Base, hi, source)
	r.Stats["base."+element+".min"] = lo
	r.Stats["base."+element+".max"] = hi
	return element
}

func estimateSpell(r *calculation.Result, kind, element string) {
	result, err := native.Estimate(kind, element, r.Modifiers)
	if err != nil {
		warn(r, "HitDPS", err.Error())
		return
	}
	r.Stats["AverageDamage"] = result.Average
	r.Stats["Speed"] = result.Rate
	r.Stats["HitDPS"] = result.DPS
	warn(r, "HitDPS", fmt.Sprintf("Оценка для одного попадания без сопротивлений цели. Базовое время %.3g с. Из поддержек учитывается только Rapid Casting I.", r.Modifiers.Resolve("Seconds", nil).Base))
}
