package native

import (
	"fmt"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// Hit моделирует одно гарантированное попадание за применение.
// Шанс и дополнительный урон критического удара задаются итоговыми числами.
type Hit struct {
	Kind            string    `json:"kind"`
	Element         string    `json:"element"`
	Min             float64   `json:"min"`
	Max             float64   `json:"max"`
	Seconds         float64   `json:"seconds"`
	IncreasedDamage float64   `json:"increasedDamage"`
	IncreasedSpeed  float64   `json:"increasedSpeed"`
	MoreDamage      []float64 `json:"moreDamage"`
	CritChance      float64   `json:"critChance"`
	CritBonus       float64   `json:"critBonus"`
}

type Damage struct {
	CritChance      float64 `json:"critChance"`
	CritBonus       float64 `json:"critBonus"`
	Min             float64 `json:"min"`
	Max             float64 `json:"max"`
	Average         float64 `json:"average"`
	Rate            float64 `json:"rate"`
	DPS             float64 `json:"dps"`
	IncreasedDamage float64 `json:"increasedDamage"`
	IncreasedSpeed  float64 `json:"increasedSpeed"`
	Multiplier      float64 `json:"multiplier"`
}

func (h Hit) validate() error {
	switch h.Kind {
	case "attack", "herald", "melee", "projectileAttack", "spell", "projectileSpell", "secondary":
	default:
		return fmt.Errorf("неизвестный тип попадания %q", h.Kind)
	}
	switch h.Element {
	case "physical", "cold", "lightning", "fire", "chaos":
	default:
		return fmt.Errorf("неизвестный тип урона %q", h.Element)
	}
	if !inRange(0, 1e9, h.Min, h.Max) || h.Max < h.Min || !inRange(0.001, 1e4, h.Seconds) {
		return fmt.Errorf("проверьте диапазон урона и время применения в секундах")
	}
	return h.validateModifiers()
}

func (h Hit) validateModifiers() error {
	if !inRange(0, 100, h.CritChance) || !inRange(0, 1e5, h.CritBonus) {
		return fmt.Errorf("проверьте шанс и дополнительный урон критического удара")
	}
	if !inRange(-100, 1e5, h.IncreasedDamage) || !inRange(-99.99, 1e5, h.IncreasedSpeed) {
		return fmt.Errorf("недопустимое увеличение урона или скорости")
	}
	if len(h.MoreDamage) > 16 || !inRange(-100, 1000, h.MoreDamage...) {
		return fmt.Errorf("допустимо до 16 множителей от −100 до 1000 процентов")
	}
	return nil
}

func (h Hit) appendTo(list *modifier.List) {
	const source = "plan.hit"
	list.Add("DamageMin", modifier.Base, h.Min, source)
	list.Add("DamageMax", modifier.Base, h.Max, source)
	list.Add("Seconds", modifier.Base, h.Seconds, source)
	list.Add("Damage", modifier.Increase, h.IncreasedDamage, source)
	list.Add("Speed", modifier.Increase, h.IncreasedSpeed, source)
	list.Add("CritChance", modifier.Base, h.CritChance, source)
	list.Add("CritBonus", modifier.Base, h.CritBonus, source)
	for i, more := range h.MoreDamage {
		list.Add("Damage", modifier.More, more, fmt.Sprintf("plan.hit.moreDamage.%d", i+1))
	}
}

func IsAttackKind(kind string) bool {
	return kind == "attack" || kind == "herald" || kind == "melee" || kind == "projectileAttack"
}

func HitScope(kind, element string) modifier.Scope {
	attack := IsAttackKind(kind)
	elemental := element == "fire" || element == "cold" || element == "lightning"
	return modifier.Scope{
		"hit":            true,
		"attackCold":     attack && element == "cold",
		"attackPhysical": attack && element == "physical",
		"meleePhysical":  kind == "melee" && element == "physical",
		element:          true,
		"elemental":      elemental, "attack": attack, "elementalAttack": elemental && attack,
		"spell":      kind == "spell" || kind == "projectileSpell",
		"melee":      kind == "melee",
		"projectile": kind == "projectileAttack" || kind == "projectileSpell",
	}
}

func spellCriticalBase(mods modifier.List, current float64) float64 {
	base := mods.Resolve("SpellBaseCrit", nil)
	if !base.Known {
		return current
	}
	for _, m := range mods {
		if m.Stat == "CritChance" && m.Kind == modifier.Base && strings.HasSuffix(m.Source, ".critical") {
			current -= m.Value
		}
	}
	return current + base.Base
}

// Итоговое значение из условий уже включает прибавки дерева.
func critical(mods modifier.List, stat string, scope modifier.Scope) float64 {
	if stat == "CritChance" && mods.Resolve("CannotCrit", scope).Base > 0 {
		return 0
	}
	if final := mods.Resolve(stat+"Final", nil); final.Known {
		return final.Base
	}
	amount := mods.Resolve(stat, scope)
	if stat == "CritChance" && scope["spell"] {
		amount.Base = spellCriticalBase(mods, amount.Base)
	}
	return max(0, amount.Apply(0, modifier.Exact))
}

// Estimate использует одинаковый набор правил для плана, мастерской и примерки.
func Estimate(kind, element string, mods modifier.List) (*Damage, error) {
	scope := HitScope(kind, element)
	scope["attackArea"] = scope["attack"] && mods.Resolve("AreaHit", nil).Base > 0
	scope["area"] = scope["attackArea"] || scope["spell"] && mods.Resolve("AreaSpell", nil).Base > 0
	lo := mods.Resolve("DamageMin", scope)
	hi := mods.Resolve("DamageMax", scope)
	if !lo.Known || !hi.Known {
		return nil, fmt.Errorf("неизвестен базовый диапазон урона")
	}
	damage := mods.Resolve("Damage", scope)
	speed := mods.Resolve("Speed", scope)
	chance, bonus := CriticalStats(mods, scope)
	h := Hit{
		Kind: kind, Element: element,
		Min: lo.Apply(0, modifier.Exact), Max: hi.Apply(0, modifier.Exact),
		Seconds:         mods.Resolve("Seconds", scope).Apply(0, modifier.Exact),
		CritChance:      chance,
		CritBonus:       bonus,
		IncreasedDamage: damage.Increased, IncreasedSpeed: speed.Increased,
	}
	if err := h.validate(); err != nil {
		return nil, err
	}
	multiplier := damage.Apply(1, modifier.Exact)
	avg := rules.Number("average_damage", h.Min, h.Max, multiplier, h.CritChance, h.CritBonus)
	lucky := WeightedLuck(mods, element, h.CritChance, h.CritBonus)
	if lucky > 0 && h.Max > h.Min {
		// Среднее большего из двух независимых равномерных бросков.
		best := rules.Number("average_damage", h.Min+(h.Max-h.Min)/3, h.Max, multiplier, h.CritChance, h.CritBonus)
		avg += (best - avg) * lucky
	}
	rate := rules.Number("skill_rate", speed.Apply(1, modifier.Exact), h.Seconds)
	if !inRange(0, math.MaxFloat64, multiplier, avg, rate, avg*rate, h.Max*multiplier) {
		return nil, fmt.Errorf("недопустимый результат расчёта попадания")
	}
	return &Damage{CritChance: h.CritChance, CritBonus: h.CritBonus,
		IncreasedDamage: damage.Increased, IncreasedSpeed: speed.Increased, Multiplier: multiplier,
		Min: h.Min * multiplier, Max: h.Max * multiplier,
		Average: avg, Rate: rate, DPS: avg * rate,
	}, nil
}

// Удача критических попаданий действует только на их долю в среднем уроне.
// Второй источник удачи не даёт ещё одного переброса.
func WeightedLuck(mods modifier.List, element string, crit, bonus float64) float64 {
	luck := LuckyChance(mods, element)
	if crit <= 0 || !mods.Resolve("LuckyCriticalDamage", nil).Known {
		return luck
	}
	weight := crit * (100 + bonus) / max(1, 10000+crit*bonus)
	return min(1, luck+(1-luck)*weight)
}

// LuckyChance возвращает долю удачных бросков для компонента урона.
func LuckyChance(mods modifier.List, element string) float64 {
	if element == "physical" && mods.Resolve("LuckyPhysicalHit", nil).Known {
		return 1
	}
	chance := mods.Resolve("LuckyHitChance", nil).Base
	if element == "lightning" {
		chance += mods.Resolve("LuckyLightningChance", nil).Base
	}
	return percent(chance) / 100
}

// При двух независимых бросках достаточно одного успеха. Два успеха
// применяют бонус дважды, поэтому его условное среднее равно 2p / P(крит).
func bifurcate(chance, bonus, cap float64) (float64, float64) {
	if cap > 0 {
		chance = min(chance, cap)
	}
	p := chance / 100
	return 100 * p * (2 - p), bonus * 2 / (2 - p)
}

// CriticalStats учитывает заданные пользователем итоговые значения.
func CriticalStats(mods modifier.List, scope modifier.Scope) (float64, float64) {
	chance := min(100, critical(mods, "CritChance", scope))
	bonus := critical(mods, "CritBonus", scope)
	if chance == 0 || mods.Resolve("CritChanceFinal", nil).Known {
		return chance, bonus
	}
	if mods.Resolve("BifurcateCrit", scope).Known {
		chance, bonus = bifurcate(chance, bonus, mods.Resolve("CritCap", scope).Base)
	}
	if !mods.Resolve("InevitableCritical", scope).Known {
		return chance, bonus
	}
	// После каждой неудачи бонус уменьшается вдвое. Сумма по всем попыткам
	// равна p + p(1-p)/2 + p(1-p)²/4 + …
	p := chance / 100
	return 100, bonus * p / (1 - (1-p)/2)
}
