package engine

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type hitParam struct {
	key, name, stat, kind string
	min, max              float64
}

var hitParams = []hitParam{
	{"hitChance", "Итоговая вероятность попадания атакой, %", "HitChance", modifier.Base, 0, 100},
	{"castSeconds", "Базовое время применения чар, с", "Seconds", modifier.Base, 0.001, 1e4},
	{"increasedDamage", "Дополнительное увеличение урона, %", "Damage", modifier.Increase, -100, 1e5},
	{"increasedSpeed", "Дополнительное увеличение скорости, %", "Speed", modifier.Increase, -99.99, 1e5},
	{"critChance", "Итоговый шанс критического удара, %", "CritChanceFinal", modifier.Base, 0, 100},
	{"critBonus", "Дополнительный критический урон, %", "CritBonusFinal", modifier.Base, 0, 1e5},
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
	attacks := clientmeta.Attacks(primaryGem(m).ID)
	attack := len(attacks) > 0
	if !validConditions(m, r, attack) {
		return ""
	}
	if attack {
		if attacks[0].Weapon == "bow" {
			return "projectileAttack"
		}
		return "melee"
	}
	return spellKind(m, r)
}

func validConditions(m build.Model, r *calculation.Result, attack bool) bool {
	skip := "hitChance"
	if attack {
		skip = "castSeconds"
	}
	valid := true
	for _, key := range slices.Sorted(maps.Keys(m.Config)) {
		switch key {
		case "customMods", "projectileSpell", skip:
			continue
		}
		if !addCondition(r, key, m.Config[key].Value) {
			valid = false
		}
	}
	return valid
}

func spellKind(m build.Model, r *calculation.Result) string {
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

func addGemDamage(r *calculation.Result, damage []any, source string) string {
	element := damage[0].(string)
	lo, hi := damage[1].(float64), damage[2].(float64)
	r.Modifiers.Add("DamageMin."+element, modifier.Base, lo, source)
	r.Modifiers.Add("DamageMax."+element, modifier.Base, hi, source)
	r.Stats["base."+element+".min"] = lo
	r.Stats["base."+element+".max"] = hi
	return element
}

func estimateHit(r *calculation.Result, kind, element string) {
	result, err := combinedHit(r, kind, element)
	if err != nil {
		warn(r, "HitDPS", err.Error())
		return
	}
	r.Stats["CritChance"], r.Stats["CritBonus"] = result.CritChance, result.CritBonus
	r.Stats["AverageDamage"] = result.Average
	r.Stats["Speed"] = result.Rate
	rate := result.Rate
	if cooldown := r.Stats["BaseCooldown"]; cooldown > 0 {
		rate = min(rate, 1/cooldown)
	}
	chance := 100.0
	if kind == "melee" || kind == "projectileAttack" {
		if hit := r.Modifiers.Resolve("HitChance", nil); hit.Known {
			chance = hit.Base
		} else {
			warn(r, "HitChance", "Для атаки принято 100% попаданий. Укажите итоговую вероятность в условиях.")
		}
		r.Stats["HitChance"] = chance
	}
	r.Stats["HitDPS"] = result.Average * rate * (chance / 100)
	warn(r, "HitDPS", "Оценка одного попадания за применение без защиты цели, повторов и состояний. Учитывается базовая перезарядка без запаса зарядов.")
}

// Преобразованная часть получает модификаторы конечного типа урона.
// Скорость, вероятность попадания и перезарядка общие для всего удара.
func combinedHit(r *calculation.Result, kind, element string) (*native.Damage, error) {
	result, err := native.Estimate(kind, element, r.Modifiers)
	if err != nil || r.Stats["ConversionPct"] == 0 {
		return result, err
	}
	r.Stats["PhysicalAverage"] = result.Average
	for _, part := range []string{"cold", "lightning"} {
		if !r.Modifiers.Resolve("DamageMin", modifier.Scope{part: true}).Known {
			continue
		}
		extra, err := native.Estimate(kind, part, r.Modifiers)
		if err != nil {
			return nil, err
		}
		r.Stats[damageMetric(part)] = extra.Average
		result.Average += extra.Average
	}
	return result, nil
}

func damageMetric(part string) string {
	if part == "cold" {
		return "ColdAverage"
	}
	return "LightningAverage"
}
