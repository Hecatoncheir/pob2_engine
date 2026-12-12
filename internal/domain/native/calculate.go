package native

import (
	"fmt"
	"maps"
	"math"
	"slices"
)

type Attributes struct {
	Strength     float64 `json:"strength"`
	Dexterity    float64 `json:"dexterity"`
	Intelligence float64 `json:"intelligence"`
}

type Base struct {
	Attributes
	Armour       float64 `json:"armour"`
	Evasion      float64 `json:"evasion"`
	EnergyShield float64 `json:"energyShield"`
}

type Plan struct {
	Version      int            `json:"version"`
	Class        string         `json:"class"`
	AscendancyID int            `json:"ascendancyId,omitempty"`
	Targets      []int          `json:"targets"`
	Choices      map[int]string `json:"choices"`
	Base         Base           `json:"base"`
	Hit          *Hit           `json:"hit,omitempty"`
}

type Result struct {
	Status           string             `json:"status"`
	Tree             string             `json:"tree"`
	Classes          []string           `json:"classes"`
	Class            string             `json:"class"`
	Start            int                `json:"start"`
	AscendancyPoints int                `json:"ascendancyPoints,omitempty"`
	Points           int                `json:"points"`
	Nodes            []Node             `json:"nodes"`
	Stats            map[string]float64 `json:"stats"`
	Totals           Base               `json:"totals"`
	Hit              *Damage            `json:"hit,omitempty"`
	Issues           []string           `json:"issues"`
	Matches          []Match            `json:"matches"`
}

func (r *Result) count(v vertex) {
	if v.Free {
		return
	}
	if v.Branch != "" {
		r.AscendancyPoints++
	} else {
		r.Points++
	}
}

func inRange(low, high float64, nums ...float64) bool {
	for _, v := range nums {
		if math.IsNaN(v) || v < low || v > high {
			return false
		}
	}
	return true
}

func (p Plan) validate() error {
	if p.Version != 1 {
		return fmt.Errorf("нужна версия плана 1")
	}
	if len(p.Targets) > 32 {
		return fmt.Errorf("допустимо до 32 целей")
	}
	b := p.Base
	if !inRange(0, 1e9, b.Strength, b.Dexterity, b.Intelligence, b.Armour, b.Evasion, b.EnergyShield) {
		return fmt.Errorf("характеристики и базовая защита должны быть от 0 до 10⁹")
	}
	if p.Hit != nil {
		return p.Hit.validate()
	}
	return nil
}

// Сначала суммируем плоские прибавки, затем применяем общий процент.
// Сохраняем дробные результаты до округления в представлении.
func totals(initial Attributes, b Base, s map[string]float64) Base {
	b.Strength += initial.Strength + s["strength"]
	b.Dexterity += initial.Dexterity + s["dexterity"]
	b.Intelligence += initial.Intelligence + s["intelligence"]
	b.Armour = (b.Armour + s["armour"]) * (1 + s["armourPct"]/100)
	b.Evasion = (b.Evasion + s["evasion"]) * (1 + s["evasionPct"]/100)
	b.EnergyShield = (b.EnergyShield + s["energyShield"]) * (1 + s["energyShieldPct"]/100)
	return b
}

// Calculate работает в памяти. Повторный запуск с тем же планом даёт те же числа.
func Calculate(p Plan, query string) (*Result, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	t, err := official()
	if err != nil {
		return nil, err
	}
	c, err := t.character(p.Class, p.AscendancyID)
	if err != nil {
		return nil, err
	}
	allocated, err := t.allocate(c, p.Targets)
	if err != nil {
		return nil, err
	}
	r := &Result{
		Status: "complete", Tree: t.Version, Classes: slices.Sorted(maps.Keys(t.Classes)),
		Class: p.Class, Start: c.Start, Nodes: []Node{},
		Stats: map[string]float64{}, Issues: []string{},
	}
	if err := t.apply(c, allocated, p.Choices, r); err != nil {
		return nil, err
	}
	r.Totals = totals(c.Attributes, p.Base, r.Stats)
	if p.Hit != nil {
		r.Hit = p.Hit.calculate(r.Stats)
	}
	r.Matches = t.search(c, allocated, query)
	if len(r.Issues) > 0 {
		r.Status = "partial"
	}
	return r, nil
}
