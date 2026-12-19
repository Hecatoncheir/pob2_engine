package engine

import (
	"regexp"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type weaponStats struct {
	Min   float64 `json:"physicalMin"`
	Max   float64 `json:"physicalMax"`
	Speed float64 `json:"attacksPerSecond"`
	Crit  float64 `json:"critChance"`
}

var localCritical = regexp.MustCompile(`^\+([0-9]+(?:[.,][0-9]+)?)% (?:to critical (?:hit|strike) chance|к шансу критического удара)$`)
var weaponRange = regexp.MustCompile(`^(?:physical damage|физический урон):\s*(\d+)\s*[-–—]\s*(\d+)$`)
var addedPhysical = regexp.MustCompile(`^(?:adds|добавляет) (?:от )?(\d+) (?:to|до) (\d+) (?:physical damage|физического урона)$`)
var weaponValue = regexp.MustCompile(`^(attacks per second|атак в секунду|critical hit chance|critical strike chance|шанс критического удара):\s*(\d+(?:[.,]\d+)?)%?$`)

type weaponProperties struct {
	header       weaponStats
	mods         modifier.List
	zeroPhysical bool
}

func (p *weaponProperties) readLine(line unsupportedLine) bool {
	s := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(line.Line), "{enchant}{rune}"))
	for _, suffix := range []string{" (augmented)", " (увеличено)", " (повышено)", " (implicit)", " (собственное)"} {
		s = strings.TrimSuffix(s, suffix)
	}
	if s == "no physical damage" || s == "не наносит физический урон" {
		p.zeroPhysical = true
		return true
	}
	if m := localCritical.FindStringSubmatch(s); m != nil {
		n, ok := parseNumber(m[1])
		if ok {
			p.mods.Add("CritChance", modifier.Base, n, line.Source)
		}
		return ok
	}
	if m := weaponRange.FindStringSubmatch(s); m != nil {
		return p.damage(m, line.Source, true)
	}
	if m := addedPhysical.FindStringSubmatch(s); m != nil {
		return p.damage(m, line.Source, false)
	}
	if m := weaponValue.FindStringSubmatch(s); m != nil {
		return p.value(m)
	}
	mods := parsePercentage(s, line.Source, true)
	if len(mods) != 1 || mods[0].Kind != modifier.Increase {
		return false
	}
	switch mods[0].Stat {
	case "Damage.physical", "Speed.attack", "CritChance":
		p.mods = append(p.mods, mods[0])
		return true
	}
	return false
}

func (p *weaponProperties) damage(m []string, source string, header bool) bool {
	lo, ok := parseNumber(m[1])
	hi, valid := parseNumber(m[2])
	if !ok || !valid || hi < lo {
		return false
	}
	if header {
		p.header.Min, p.header.Max = lo, hi
		return true
	}
	p.mods.Add("Min", modifier.Base, lo, source)
	p.mods.Add("Max", modifier.Base, hi, source)
	return true
}

func (p *weaponProperties) value(m []string) bool {
	n, ok := parseNumber(m[2])
	if !ok || n <= 0 {
		return false
	}
	switch m[1] {
	case "attacks per second", "атак в секунду":
		p.header.Speed = n
	default:
		p.header.Crit = n
	}
	return true
}

// Заголовки клиента уже содержат качество и локальные свойства.
func (e *equipment) applyWeapon() {
	base := e.definition.Weapon
	if base[2] <= 0 {
		return
	}
	var p weaponProperties
	p.mods = append(p.mods, e.runes.weapon...)
	var skipped []unsupportedLine
	for _, line := range e.unknown {
		if !p.readLine(line) {
			skipped = append(skipped, line)
		}
	}
	e.unknown = skipped
	stats := p.header
	if p.zeroPhysical {
		stats.Min, stats.Max = 0, 0
	} else if stats.Max == 0 {
		p.mods.Add("Damage.physical", modifier.More, e.quality, "quality")
		scope := modifier.Scope{"physical": true}
		damage := p.mods.Resolve("Damage", scope)
		stats.Min = damage.Apply(float64(base[0])+p.mods.Resolve("Min", nil).Base, modifier.Floor)
		stats.Max = damage.Apply(float64(base[1])+p.mods.Resolve("Max", nil).Base, modifier.Floor)
	}
	if stats.Speed == 0 {
		stats.Speed = p.mods.Resolve("Speed", modifier.Scope{"attack": true}).Apply(1000/float64(base[2]), modifier.Exact)
	}
	if stats.Crit == 0 {
		stats.Crit = p.mods.Resolve("CritChance", nil).Apply(float64(base[3])/100, modifier.Exact)
	}
	if stats.Speed > 0 && (stats.Max > 0 || p.zeroPhysical) {
		e.weapon = &stats
	}
}
