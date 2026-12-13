package engine

import (
	"regexp"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Итоговый процент в заголовке уже учитывает локальные свойства щита.
var shieldHeader = regexp.MustCompile(`^(?:chance to block|block chance|шанс блока|шанс блокировать):\s*([0-9]+)%([ ]\((?:augmented|увеличено|повышено)\))?$`)
var blockLine = regexp.MustCompile(`^([+]?[0-9]+)% (.+)$`)

func blockProperty(line, source string) modifier.List {
	p := blockLine.FindStringSubmatch(line)
	if p == nil {
		return nil
	}
	switch p[2] {
	case "chance to block", "to block chance", "шанс блока", "к шансу блока":
		return flatProperty("BlockChance", p[1], source)
	case "to maximum block chance", "к максимуму шанса блока":
		return flatProperty("BlockLimit", p[1], source)
	case "increased block chance", "increased chance to block", "увеличение шанса блока", "повышение шанса блока":
		n, ok := parseNumber(p[1])
		if ok {
			return modifier.List{{Stat: "BlockChance", Kind: modifier.Increase, Value: n, Source: source}}
		}
	}
	return nil
}

func (e *equipment) readShield(line, source string) bool {
	if p := shieldHeader.FindStringSubmatch(line); p != nil {
		n, ok := parseNumber(p[1])
		if !ok || n > 100 || e.shieldValue != nil {
			return false
		}
		e.shieldValue = &modifier.Modifier{Stat: "ShieldBlock", Kind: modifier.Base, Value: n, Source: source}
		return true
	}
	mods := blockProperty(trimImplicit(line), source)
	if len(mods) == 0 || mods[0].Stat != "BlockChance" {
		return false
	}
	e.blockMods = append(e.blockMods, mods...)
	return true
}

func (e *equipment) applyShield() {
	if e.definition.Block == 0 {
		if e.shieldValue != nil {
			e.unknown = append(e.unknown, unsupportedLine{Line: "Шанс блока без подтверждённой базы щита", Source: e.shieldValue.Source})
		}
		e.mods = append(e.mods, e.blockMods...)
		return
	}
	if e.shieldValue != nil {
		e.mods = append(e.mods, *e.shieldValue)
		return
	}
	value := e.blockMods.Resolve("BlockChance", nil).Apply(e.definition.Block, modifier.Floor)
	e.mods.Add("ShieldBlock", modifier.Base, min(100, value), "base")
}
