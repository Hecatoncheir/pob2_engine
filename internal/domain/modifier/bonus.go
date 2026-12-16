package modifier

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"regexp"
	"strconv"
	"strings"
)

// Сопоставляем всю строку GGG. Условные свойства и составные описания
// нельзя сокращать до первой численной прибавки.
var amountPattern = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)?`)

var additional = rules.Table("property")
var thornsRange = regexp.MustCompile(`^([0-9]+) to ([0-9]+) (physical|fire|cold|lightning|chaos) thorns damage$`)

// Диапазон шипов не относится к базовому урону оружия.
func thornsProperty(line, source string) List {
	p := thornsRange.FindStringSubmatch(line)
	if p == nil {
		return nil
	}
	lo, err1 := strconv.Atoi(p[1])
	hi, err2 := strconv.Atoi(p[2])
	if err1 != nil || err2 != nil || hi < lo {
		return nil
	}
	var result List
	result.Add("ThornsBase."+p[3], Base, (float64(lo)+float64(hi))/2, source)
	return result
}

// Additional объединяет новые правила дерева и предметов. Правила из
// числовых полей экспорта дерева сюда не включаем.
func Additional(line, source string) List {
	line = strings.ToLower(line)
	switch line {
	case "no inherent mana regeneration":
		return armourFlag("NoInherentManaRegen", source)
	case "while you are not on low mana, you and allies in your presence have unholy might":
		return armourFlag("Conduit", source)
	case "enemies in your presence have exposure":
		return armourFlag("PresenceExposure", source)
	case "physical damage with hits is lucky":
		return armourFlag("LuckyPhysicalHit", source)
	case "fully broken armour you inflict also increases fire damage taken from hits":
		return armourFlag("ArmourBreakFire", source)
	case "fully broken armour you inflict increases all damage taken from hits instead":
		return armourFlag("ArmourBreakAll", source)
	}
	if strings.HasSuffix(line, " thorns damage") && strings.Contains(line, " to ") {
		return thornsProperty(line, source)
	}
	if mods := lightningFlag(line, source); mods != nil {
		return mods
	}
	mods, condition := Property(line, source)
	if condition != "" {
		return nil
	}
	return mods
}

// Property не теряет условие YAML. Вызывающий код обязан проверить его до применения.
func Property(line, source string) (List, string) {
	line = strings.ToLower(strings.TrimSpace(line))
	pos := amountPattern.FindStringIndex(line)
	if pos == nil {
		return nil, ""
	}
	rule, ok := additional[line[:pos[0]]+"#"+line[pos[1]:]]
	if !ok {
		return nil, ""
	}
	value, err := strconv.ParseFloat(strings.Replace(line[pos[0]:pos[1]], ",", ".", 1), 64)
	if err != nil || value > 1e9 {
		return nil, ""
	}
	var mods List
	for _, stat := range strings.Fields(rule.Stat) {
		mods.Add(stat, rule.Kind, rule.Apply(value), source)
	}
	return mods, rule.Condition
}

func armourFlag(key, source string) List {
	var mods List
	mods.Add(key, Base, 1, source)
	return mods
}
