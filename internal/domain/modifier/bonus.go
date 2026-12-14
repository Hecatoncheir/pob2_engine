package modifier

import (
	"regexp"
	"strconv"
	"strings"
)

// Сопоставляем всю строку GGG. Условные свойства и составные описания
// нельзя сокращать до первой численной прибавки.
var amountPattern = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?`)

// У каждого правила одна численная величина. Два показателя в одной
// строке, например скорости приспешников, получают её независимо.
type bonusRule struct {
	stats, kind string
	sign        float64
}

func bonusRules() map[string]bonusRule {
	rules := map[string]bonusRule{}
	add := func(stats, en, ru string) {
		rules["#% increased "+en] = bonusRule{stats, Increase, 1}
		rules["#% reduced "+en] = bonusRule{stats, Increase, -1}
		for _, prefix := range []string{"#% повышение ", "#% увеличение "} {
			rules[prefix+ru] = bonusRule{stats, Increase, 1}
		}
		for _, prefix := range []string{"#% снижение ", "#% уменьшение "} {
			rules[prefix+ru] = bonusRule{stats, Increase, -1}
		}
	}
	add("FreezeBuildup", "freeze buildup", "накопления заморозки")
	add("Damage.attackArea", "attack area damage", "урона атаками по области")
	add("AttackArea", "area of effect for attacks", "области действия атак")
	add("LifeRecovery", "life recovery rate", "скорости восстановления здоровья")
	add("LifeFlaskAmount", "life recovery from flasks", "восстановления здоровья от флаконов")
	add("ManaFlaskAmount", "mana recovery from flasks", "восстановления маны от флаконов")
	add("LifeFlaskAmount ManaFlaskAmount", "life and mana recovery from flasks", "восстановления здоровья и маны от флаконов")
	add("LifeFlaskGain ManaFlaskGain", "flask charges gained", "получаемых зарядов флаконов")
	add("LifeFlaskGain", "life flask charges gained", "получаемых зарядов флаконов жизни")
	add("ManaFlaskGain", "mana flask charges gained", "получаемых зарядов флаконов маны")
	add("ManaRegenRate", "mana regeneration rate", "скорости регенерации маны")
	add("LifeRegenRate", "life regeneration rate", "скорости регенерации здоровья")
	add("EnergyShieldRechargeRate", "energy shield recharge rate", "скорости перезарядки энергетического щита")
	add("MovementSpeed", "movement speed", "скорости передвижения")
	add("ProjectileSpeed", "projectile speed", "скорости снарядов")
	add("SkillDuration", "skill effect duration", "длительности эффекта умения")
	add("CooldownRecovery", "cooldown recovery rate", "скорости перезарядки умений")
	add("Accuracy", "accuracy rating", "глобальной меткости")
	add("Damage.elementalAttack", "elemental damage with attacks", "урона от стихий от умений атак")
	add("Damage.dot", "damage over time", "постепенного урона")
	add("Speed.melee", "melee attack speed", "скорости атаки в ближнем бою")
	add("Str", "strength", "силы")
	add("Dex", "dexterity", "ловкости")
	add("Int", "intelligence", "интеллекта")
	add("Str Dex Int", "attributes", "характеристик")
	add("Speed.attack Speed.spell", "attack and cast speed", "скорости атаки и сотворения чар")
	pair := func(stats, kind, en, ru string) {
		rules[en] = bonusRule{stats, kind, 1}
		rules[ru] = rules[en]
	}
	pair("LifeFlaskRegen", Base, "life flasks gain # charges per second", "флаконы жизни получают # зарядов в секунду")
	pair("ManaFlaskRegen", Base, "mana flasks gain # charges per second", "флаконы маны получают # зарядов в секунду")
	pair("ArmourBreak.critical", Increase, "critical hits break #% increased armour", "критические удары разрушают на #% больше брони")
	pair("ArmourBreak", Increase, "break #% increased armour", "разрушение брони увеличено на #%")
	pair("ArmourBreakFromHit", Base, "break armour equal to #% of hit damage dealt", "разрушение брони в размере #% от нанесённого ударами урона")
	add("ArmourBreakDuration", "armour break duration", "длительности разрушения брони")
	add("ArmourBreakEffect", "effect of fully broken armour", "эффекта полностью разрушенной брони")
	pair("LifeRegenRate", Base, "regenerate # life per second", "регенерация # здоровья в секунду")
	pair("ManaRegenRate", Base, "regenerate # mana per second", "регенерация # маны в секунду")
	pair("ManaRegenPct", Base, "regenerate #% of maximum mana per second", "регенерация #% маны в секунду")
	pair("Accuracy", Base, "+# to accuracy rating", "+# к меткости")
	pair("EnergyShieldRechargeStart", Increase, "#% faster start of energy shield recharge", "#% ускорение начала перезарядки энергетического щита")
	pair("MinionDamage", Increase, "minions deal #% increased damage", "приспешники имеют #% увеличение урона")
	pair("MinionLife", Increase, "minions have #% increased maximum life", "приспешники имеют #% увеличение максимума здоровья")
	pair("MinionAttackSpeed", Increase, "minions have #% increased attack speed", "приспешники имеют #% повышение скорости атаки")
	pair("MinionCastSpeed", Increase, "minions have #% increased cast speed", "приспешники имеют #% повышение скорости сотворения чар")
	pair("MinionAttackSpeed MinionCastSpeed", Increase, "minions have #% increased attack and cast speed", "приспешники имеют #% повышение скорости атаки и сотворения чар")
	pair("MinionMovementSpeed", Increase, "minions have #% increased movement speed", "приспешники имеют #% повышение скорости передвижения")
	pair("MinionCritBonus", Increase, "minions have #% increased critical damage bonus", "#% увеличение бонуса к критическому урону приспешников")
	addRecovery(rules)
	addAilments(rules)
	addLightning(rules)
	return rules
}

var additional = bonusRules()

// Additional объединяет новые правила дерева и предметов. Правила из
// числовых полей экспорта дерева сюда не включаем.
func Additional(line, source string) List {
	line = strings.ToLower(line)
	switch line {
	case "fully broken armour you inflict also increases fire damage taken from hits":
		return armourFlag("ArmourBreakFire", source)
	case "fully broken armour you inflict increases all damage taken from hits instead":
		return armourFlag("ArmourBreakAll", source)
	}
	if mods := lightningFlag(line, source); mods != nil {
		return mods
	}
	pos := amountPattern.FindStringIndex(line)
	if pos == nil {
		return nil
	}
	rule, ok := additional[line[:pos[0]]+"#"+line[pos[1]:]]
	if !ok {
		return nil
	}
	value, err := strconv.ParseFloat(strings.Replace(line[pos[0]:pos[1]], ",", ".", 1), 64)
	if err != nil || value > 1e9 {
		return nil
	}
	var mods List
	for _, stat := range strings.Fields(rule.stats) {
		mods.Add(stat, rule.kind, value*rule.sign, source)
	}
	return mods
}

func armourFlag(key, source string) List {
	var mods List
	mods.Add(key, Base, 1, source)
	return mods
}
