package engine

import (
	"fmt"
	"maps"
	"math"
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

func grantedAttackKind(m build.Model, r *calculation.Result, a clientmeta.Action) string {
	if !validConditions(m, r, true) {
		return ""
	}
	if a.Has("Projectile") {
		return "projectileAttack"
	}
	return "melee"
}

func hitConditions(m build.Model, r *calculation.Result) string {
	addTextModifiers(m.Config["customMods"].Value, "config.customMods", r)
	if m.Config["disablePartyAura"].Value != "true" {
		addTextModifiers(m.PartyAura, "party.aura", r)
	}
	if c, ok := grantedAction(primaryGem(m).ID); ok && c.Root.Kind == "attack" {
		return grantedAttackKind(m, r, c.Root)
	}
	attacks := clientmeta.Attacks(primaryGem(m).ID)
	_, _, linked := clientmeta.LinkedAttack(primaryGem(m).ID)
	linked = linked || conductiveSkill(primaryGem(m).ID)
	_, herald := heraldHit(primaryGem(m).ID)
	_, chain, sequenceAttack := attackSequence(primaryGem(m))
	attack := len(attacks) > 0 || linked || herald || sequenceAttack
	if !validConditions(m, r, attack) {
		return ""
	}
	if herald {
		return "herald"
	}
	if linked {
		return "attack"
	}
	if attack {
		return chain.weaponKind(m, attacks, sequenceAttack)
	}
	if clientmeta.ChargeAction(primaryGem(m).ID).Kind == "warcry" {
		return "secondary"
	}
	return spellKind(m, r)
}

func projectileWeapon(kind string, g build.Gem) bool {
	// Метка Projectile может относиться только к побочному эффекту удара.
	if g.ID == oilBarrageGem {
		return true
	}
	return spellFlag(g.ID, g.StatSet, "base_is_projectile") || kind == "bow" || kind == "crossbow" || (g.StatSet == 2 && clientmeta.ChargeAction(g.ID).Kind == "thunder")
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
	case "":
		gem := primaryGem(m)
		if gem.ID == darkEffigy || gem.ID == flameEffigy || spellFlag(gem.ID, gem.StatSet, "base_is_projectile") {
			return "projectileSpell"
		}
		return "spell"
	case "false":
		return "spell"
	case "true":
		return "projectileSpell"
	default:
		warn(r, "config.projectileSpell", "Неизвестно, применять ли свойства снарядов.")
		return ""
	}
}

func addCondition(r *calculation.Result, key, text string) bool {
	if key == "battleScenario" || key == "combatMode" || key == "thresholdMode" {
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
		if _, ok := r.Stats["QualityEffectDurationMs"]; ok {
			warn(r, source+".quality", fmt.Sprintf("Качество камня %s учтено частично. Прибавка к длительности рассчитана, для остальных свойств нужна проверка.", g.ID))
			return
		}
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
	chance, attack := prepareHit(r, kind, encounter, valid)
	detonatingStages(r, kind, element)
	pactHits(r, kind, element)
	result, err := combinedHit(r, kind, element)
	if err != nil {
		warn(r, "HitDPS", err.Error())
		return
	}
	r.Stats["CritChance"], r.Stats["CritBonus"] = result.CritChance, result.CritBonus
	if attack && result.Average > 0 {
		parryHit(r, kind, element, result.Average)
	}
	r.Stats["AverageDamage"] = result.Average
	conduitHit(r, kind)
	recordHitRate(r, result, attack, valid, chance, encounter)
}

func limitByCooldown(s map[string]float64, rate float64) float64 {
	if s["BaseCooldown"] <= 0 || s["FreeWarcry"] != 0 || s["PerfectDrawNoCooldown"] > 0 {
		return rate
	}
	if s["Cooldown"] <= 0 {
		return 0
	}
	return min(rate, 1/s["Cooldown"])
}

func recordHitRate(r *calculation.Result, result *native.Damage, attack, valid bool, chance float64, encounter native.Encounter) {
	if r.Stats["AverageHitOnly"] > 0 {
		return
	}
	if r.Stats["KineticOverload"] > 0 {
		r.Stats["Speed"] = 1 / (r.Stats["KineticHoldSeconds"] + r.Stats["KineticEndSeconds"])
		r.Stats["HitDPS"] = 0
		return
	}
	if rate, ok := r.Stats["HeraldRate"]; ok {
		r.Stats["Speed"] = rate
		r.Stats["UsesPerSecond"] = rate
		r.Stats["SuccessfulHitsPerSecond"] = rate
		r.Stats["HitDPS"] = rate * result.Average
		return
	}
	rate := boltRate(r, result.Rate)
	if r.Stats["CycloneSustainTimePct"] > 0 {
		rate = finishCycloneRate(r, rate)
	} else {
		rate = finishChannelCost(r, rate)
	}
	if rate <= 0 {
		return
	}
	r.Stats["Speed"] = rate
	actionProtection(r, rate)
	rate = limitByCooldown(r.Stats, rate)
	if rate <= 0 {
		return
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
	r.Stats["HitDPS"] = result.Average * rate * (chance / 100)
	diagnostic(r, "info", "HitDPS", "Базовый DPS основного умения. Оценка одного попадания за применение без защиты цели, повторов и состояний. Учитывается перезарядка без запаса зарядов.")
}

func prepareHit(r *calculation.Result, kind string, encounter native.Encounter, valid bool) (float64, bool) {
	if a := r.Modifiers.Resolve("AttackArea", nil); a.Known && r.Modifiers.Resolve("AreaHit", nil).Base > 0 {
		r.Stats["AttackAreaPct"] = a.Increased
	}
	chance := 100.0
	attack := native.IsAttackKind(kind)
	if attack && (valid || encounter.HitChance != nil) {
		chance = encounter.AttackChance(r.Stats, r.Modifiers)
		if r.Modifiers.Resolve("AlwaysHit", nil).Known {
			chance = 100
		}
		r.Stats["HitChance"] = chance
		if extra := r.Stats["ExcessAccuracyBonus"]; extra > 0 {
			r.Modifiers.Add("CritChance.attack", modifier.Base, extra, "accuracy.excess")
		}
	}
	return chance, attack
}

// Меткость проверяет подтверждение крита также при успешном попадании.
// Явное итоговое значение из условий уже учитывает эту проверку.
func rollHit(r *calculation.Result, kind, element string) (*native.Damage, error) {
	result, err := native.Estimate(kind, element, r.Modifiers)
	if err != nil {
		return result, err
	}
	if element == "physical" && r.Stats["AttackDamagePct"] > 0 {
		r.Stats["BaseAttackCritChance"] = result.CritChance
	}
	if chance, ok := r.Stats["HitChance"]; ok && r.Stats["AttackDamagePct"] > 0 && !r.Modifiers.Resolve("CritChanceFinal", nil).Known {
		result.CritChance = rules.Number("confirmed_crit", result.CritChance, chance)
	}
	// Ввод произвольного диапазона допускает дробные значения.
	if r.Stats["AttackDamagePct"] == 0 && !hasGemRange(r.Stats) {
		return result, nil
	}
	mean := rules.Number("attack_mean", result.Min, result.Max)
	lucky := native.WeightedLuck(r.Modifiers, element, result.CritChance, result.CritBonus)
	if element == "lightning" && r.Modifiers.Resolve("ExtremeLightning", nil).Known {
		// При равновероятных концах диапазона удачный бросок выбирает максимум в 3 случаях из 4.
		lucky *= 1.5
	}
	mean += lucky * (math.Round(result.Max) - math.Round(result.Min)) / 6
	result.Average = mean * rules.Number("critical_factor", result.CritChance, result.CritBonus)
	result.DPS = result.Average * result.Rate
	return result, nil
}

func damageMetric(part string) string {
	return strings.ToUpper(part[:1]) + part[1:] + "Average"
}

func applyTiming(r *calculation.Result) {
	resolveDimensions(r)
	if base, known := r.Stats["BaseDuration"]; known {
		r.Stats["Duration"] = max(0, r.Modifiers.Resolve("SkillDuration", nil).Apply(base, modifier.Exact))
	}
	base, known := r.Stats["BaseCooldown"]
	if !known {
		return
	}
	if r.Stats["FreeWarcry"] > 0 || r.Stats["PerfectDrawNoCooldown"] > 0 {
		r.Stats["Cooldown"] = 0
		return
	}
	rate := r.Modifiers.Resolve("CooldownRecovery", modifier.Scope{"trap": r.Stats["TrapThrow"] > 0}).Apply(1, modifier.Exact)
	if rate <= 0 {
		warn(r, "Cooldown", "Скорость перезарядки должна быть положительной.")
		return
	}
	r.Stats["Cooldown"] = base / rate
}

func (chain sequenceRule) weaponKind(m build.Model, attacks []clientmeta.Attack, sequenceAttack bool) string {
	if sequenceAttack {
		return chain.hitKind()
	}
	if projectileWeapon(attacks[0].Weapon, primaryGem(m)) {
		return "projectileAttack"
	}
	if attacks[0].Weapon == "no_weapon" {
		return "attack"
	}
	if id := primaryGem(m).ID; id == flameBreathGem || id == bladeVortexGem || id == toxicPustuleGem || isPalmSkill(id) {
		return "attack"
	}
	return "melee"
}
