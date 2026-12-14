// Package modifier объединяет числовые свойства из всех источников расчёта.
package modifier

import (
	"math"
	"strings"
)

// Суффикс показателя задаёт область действия, например Damage.spell.
// Источник нужен для отчёта и не влияет на формулу.
type Modifier struct {
	Stat   string  `json:"stat"`
	Kind   string  `json:"kind"`
	Value  float64 `json:"value"`
	Source string  `json:"source"`
}

const (
	Base     = "BASE"
	Increase = "INC"
	More     = "MORE"
)

type List []Modifier

func (l *List) Add(stat, kind string, value float64, source string) {
	*l = append(*l, Modifier{Stat: stat, Kind: kind, Value: value, Source: source})
}

// Scope задаёт применимые признаки конкретного действия.
type Scope map[string]bool

type Amount struct {
	Known                       bool
	Base, Increased, MoreFactor float64
}

// Resolve сохраняет различие между отсутствующим эффектом и явным нулём.
func (l List) Resolve(stat string, scope Scope) Amount {
	a := Amount{MoreFactor: 1}
	for _, m := range l {
		name, tag, scoped := strings.Cut(m.Stat, ".")
		if name != stat || scoped && !scope[tag] {
			continue
		}
		switch m.Kind {
		case Base:
			a.Base += m.Value
		case Increase:
			a.Increased += m.Value
		case More:
			a.MoreFactor *= (100 + m.Value) / 100
		default:
			continue
		}
		a.Known = true
	}
	return a
}

type Rounding int

const (
	Exact Rounding = iota
	Floor
	Nearest
)

// Apply округляет только итог. Отдельные множители не складываются.
func (a Amount) Apply(initial float64, rounding Rounding) float64 {
	value := (initial + a.Base) * (100 + a.Increased) / 100 * a.MoreFactor
	if rounding == Nearest {
		return math.Round(value)
	}
	if rounding == Floor {
		// Двоичное представление множителя может дать 114,999… вместо
		// 115 при 100 × 1,15. Компенсируем только один шаг float64.
		if a.MoreFactor != 1 {
			value = math.Nextafter(value, math.Inf(1))
		}
		return math.Floor(value)
	}
	return value
}
