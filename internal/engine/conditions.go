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
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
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
	for _, field := range offenceFields {
		options = append(options, row{"id": field.key, "name": field.name, "type": field.kind})
	}
	for _, field := range encounterFields {
		options = append(options, row{"id": field.key, "name": field.name, "type": field.kind})
	}
	for _, p := range hitParams {
		options = append(options, row{"id": p.key, "name": p.name, "type": "float"})
	}
	options = append(options, encounterOptions()...)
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
	_, _, linked := clientmeta.LinkedAttack(primaryGem(m).ID)
	attack := len(attacks) > 0 || linked
	if !validConditions(m, r, attack) {
		return ""
	}
	if linked {
		return "attack"
	}
	if attack {
		if projectileWeapon(attacks[0].Weapon, primaryGem(m)) {
			return "projectileAttack"
		}
		return "melee"
	}
	if clientmeta.ChargeAction(primaryGem(m).ID).Kind == "warcry" {
		return "secondary"
	}
	return spellKind(m, r)
}

func projectileWeapon(kind string, g build.Gem) bool {
	return kind == "bow" || kind == "crossbow" || (g.StatSet == 2 && clientmeta.ChargeAction(g.ID).Kind == "thunder")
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
	if key == "combatMode" || key == "thresholdMode" {
		return true
	}
	if key == "enemyProfile" || key == "enemyResistanceSet" || key == "stormOrder" {
		return checkSequence(r, key, text)
	}
	if isOffenceField(key) || isEncounterField(key) || key == "areaLevel" || isPointCondition(key) || resourceCondition(r, key, text) {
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

func estimateHit(r *calculation.Result, kind, element string, encounter native.Encounter, valid bool) {
	if r.Modifiers.Resolve("AreaHit", nil).Base > 0 {
		if a := r.Modifiers.Resolve("AttackArea", nil); a.Known {
			r.Stats["AttackAreaPct"] = a.Increased
		}
	}
	chance := 100.0
	attack := kind == "melee" || kind == "projectileAttack"
	if attack && (valid || encounter.HitChance != nil) {
		chance = encounter.AttackChance(r.Stats, r.Modifiers)
		r.Stats["HitChance"] = chance
	}
	result, err := combinedHit(r, kind, element)
	if err != nil {
		warn(r, "HitDPS", err.Error())
		return
	}
	r.Stats["CritChance"], r.Stats["CritBonus"] = result.CritChance, result.CritBonus
	r.Stats["AverageDamage"] = result.Average
	rate := boltRate(r, result.Rate)
	if rate <= 0 {
		return
	}
	r.Stats["Speed"] = rate
	if r.Stats["BaseCooldown"] > 0 {
		if r.Stats["Cooldown"] <= 0 {
			return
		}
		rate = min(rate, 1/r.Stats["Cooldown"])
	}
	if attack {
		r.Stats["HitDPSBeforeAccuracy"] = result.Average * rate
		if !valid && encounter.HitChance == nil {
			return
		}
		if _, estimated := r.Stats["EstimatedHitChance"]; estimated {
			assumption(r, "HitChance", "Шанс попадания оценён по меткости, расстоянию и уклонению цели. Итоговый шанс из игры можно задать в условиях.")
		}
	}
	r.Stats["UsesPerSecond"] = rate
	r.Stats["SuccessfulHitsPerSecond"] = rate * (chance / 100)
	if r.Stats["AddedAttackDamage"] == 0 && r.Stats["ConversionPct"] == 0 && r.Stats["ExtraLightningPct"] == 0 && r.Stats["LightningAsColdPct"] == 0 {
		r.Stats[damageMetric(element)] = result.Average
	}
	r.Stats["HitDPS"] = result.Average * rate * (chance / 100)
	diagnostic(r, "info", "HitDPS", "Базовый DPS основного умения. Оценка одного попадания за применение без защиты цели, повторов и состояний. Учитывается перезарядка без запаса зарядов.")
}

// Меткость проверяет подтверждение крита также при успешном попадании.
// Явное итоговое значение из условий уже учитывает эту проверку.
func attackRoll(r *calculation.Result, kind, element string) (*native.Damage, error) {
	result, err := native.Estimate(kind, element, r.Modifiers)
	if err != nil || r.Stats["AttackDamagePct"] == 0 {
		return result, err
	}
	if element == "physical" {
		r.Stats["BaseAttackCritChance"] = result.CritChance
	}
	if chance, ok := r.Stats["HitChance"]; ok && !r.Modifiers.Resolve("CritChanceFinal", nil).Known {
		result.CritChance = rules.Number("confirmed_crit", result.CritChance, chance)
	}
	mean := rules.Number("attack_mean", result.Min, result.Max)
	result.Average = mean * rules.Number("critical_factor", result.CritChance, result.CritBonus)
	result.DPS = result.Average * result.Rate
	return result, nil
}

// Преобразованная часть получает модификаторы конечного типа урона.
// Скорость, вероятность попадания и перезарядка общие для всего удара.
func combinedHit(r *calculation.Result, kind, element string) (*native.Damage, error) {
	if r.Stats["AttackDamagePct"] == 0 && r.Stats["ConversionPct"] == 0 && r.Stats["AddedAttackDamage"] == 0 {
		return spellWithExtra(r, kind, element)
	}
	result, err := attackRoll(r, kind, element)
	if err != nil {
		return result, err
	}
	r.Stats["PhysicalAverage"] = result.Average
	for _, part := range []string{"cold", "lightning", "fire", "chaos"} {
		if !r.Modifiers.Resolve("DamageMin", modifier.Scope{part: true}).Known {
			continue
		}
		extra, err := attackRoll(r, kind, part)
		if err != nil {
			return nil, err
		}
		r.Stats[damageMetric(part)] = extra.Average
		result.Average += extra.Average
	}
	return result, nil
}

func damageMetric(part string) string {
	return strings.ToUpper(part[:1]) + part[1:] + "Average"
}

func applyTiming(r *calculation.Result) {
	if base, known := r.Stats["BaseDuration"]; known {
		r.Stats["Duration"] = max(0, r.Modifiers.Resolve("SkillDuration", nil).Apply(base, modifier.Exact))
	}
	base, known := r.Stats["BaseCooldown"]
	if !known {
		return
	}
	rate := r.Modifiers.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact)
	if rate <= 0 {
		warn(r, "Cooldown", "Скорость перезарядки должна быть положительной.")
		return
	}
	r.Stats["Cooldown"] = base / rate
}
