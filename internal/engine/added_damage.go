package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"regexp"
	"strings"
)

// Числа без указания типа в строке Elemental Damage неоднозначны.
// Разбираем только явные типы и диапазоны из описания предмета.
var damageWords = map[string]string{
	"physical damage": "physical", "физического урона": "physical",
	"cold damage": "cold", "урона от холода": "cold", "урона холодом": "cold",
	"fire damage": "fire", "урона от огня": "fire", "урона огнём": "fire",
	"lightning damage": "lightning", "урона от молнии": "lightning", "урона молнией": "lightning",
	"chaos damage": "chaos", "урона хаосом": "chaos", "урона от хаоса": "chaos",
}

var flatHit = regexp.MustCompile(`^(?:adds|добавляет) (?:от )?([0-9]+) (?:to|до) ([0-9]+) (.+)$`)

func attackRange(line unsupportedLine, local bool) modifier.List {
	text := trimImplicit(strings.ToLower(line.Line))
	parts := flatHit.FindStringSubmatch(text)
	if parts == nil {
		return nil
	}
	typ := strings.TrimSuffix(strings.TrimSuffix(parts[3], " to attacks"), " к атакам")
	stat := damageWords[typ]
	if stat == "" || typ == parts[3] && (!local || stat == "physical") {
		return nil
	}
	low, ok := parseNumber(parts[1])
	high, valid := parseNumber(parts[2])
	if !ok || !valid || low > high {
		return nil
	}
	if local && typ == parts[3] {
		line.Source += ".weaponLocal"
	}
	var list modifier.List
	list.Add("AddedMin."+stat, modifier.Base, low, line.Source)
	list.Add("AddedMax."+stat, modifier.Base, high, line.Source)
	return list
}

// Локальные прибавки к физическому урону уже вошли в диапазон оружия.
// Глобальные свойства не меняют его заголовок и не действуют на чары.
func (e *equipment) attackBonuses() {
	if e.unverified || e.definition.ID == "" {
		return
	}
	var rest []unsupportedLine
	for _, line := range e.unknown {
		mods := attackRange(line, e.weapon != nil)
		if len(mods) == 0 {
			rest = append(rest, line)
			continue
		}
		e.mods = append(e.mods, mods...)
	}
	e.unknown = rest
}

func addedRange(mods modifier.List, element string) (float64, float64) {
	scope := modifier.Scope{element: true}
	return mods.Resolve("AddedMin", scope).Base, mods.Resolve("AddedMax", scope).Base
}

func addAttackRanges(r *calculation.Result, w weaponStats, attack clientmeta.Attack, source, item string) {
	lo, hi := addedRange(r.Modifiers, "physical")
	w.Min += lo
	w.Max += hi
	converted := attack.Conversion
	for _, pct := range attack.SplitConversion {
		converted += pct
	}
	addRange(r, "physical", w, 1-converted/100, item)
	if converted > 0 {
		r.Stats["ConversionPct"] = converted
		addConversions(r, w, attack, source)
	}
	for _, part := range []string{"cold", "lightning", "fire", "chaos"} {
		low, high := addedRange(r.Modifiers, part)
		if high == 0 {
			continue
		}
		addRange(r, part, weaponStats{Min: low, Max: high}, 1, source+".added")
		r.Stats["AddedAttackDamage"] += (low + high) / 2
	}
}

func addConversions(r *calculation.Result, w weaponStats, attack clientmeta.Attack, source string) {
	if attack.Conversion > 0 {
		addRange(r, attack.Element, w, attack.Conversion/100, source+".conversion")
	}
	for _, element := range []string{"fire", "cold", "lightning", "chaos"} {
		pct := attack.SplitConversion[element]
		if pct > 0 {
			addRange(r, element, w, pct/100, source+".conversion")
			r.Stats["ConversionPct."+element] = pct
		}
	}
}
