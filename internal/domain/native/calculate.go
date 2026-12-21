package native

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resistance"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
)

type Attributes struct {
	Strength     float64 `json:"strength"`
	Dexterity    float64 `json:"dexterity"`
	Intelligence float64 `json:"intelligence"`
}

type Base struct {
	ShieldBlock float64 `json:"shieldBlock,omitempty"`
	Attributes
	resource.Values
	Armour       float64 `json:"armour"`
	Evasion      float64 `json:"evasion"`
	EnergyShield float64 `json:"energyShield"`
}

type Plan struct {
	Target         *Target           `json:"target,omitempty"`
	Encounter      *Encounter        `json:"encounter,omitempty"`
	Rewards        Rewards           `json:"rewards,omitempty"`
	AreaLevel      int               `json:"areaLevel,omitempty"`
	Resistances    resistance.Values `json:"resistances,omitempty"`
	MaxResistances resistance.Values `json:"maxResistances,omitempty"`
	Level          int               `json:"level,omitempty"`
	Reserved       resource.Values   `json:"reserved,omitempty"`
	Version        int               `json:"version"`
	Class          string            `json:"class"`
	AscendancyID   int               `json:"ascendancyId,omitempty"`
	Targets        []int             `json:"targets"`
	Choices        map[int]string    `json:"choices"`
	Base           Base              `json:"base"`
	Hit            *Hit              `json:"hit,omitempty"`
}

type Result struct {
	conditions       Conditions
	needsRage        bool
	Budget           Budget             `json:"pointBudget"`
	Derived          map[string]float64 `json:"derived"`
	DefenceBase      map[string]float64 `json:"defenceBase"`
	Resistances      map[string]float64 `json:"resistances"`
	Level            int                `json:"level"`
	Reserved         resource.Values    `json:"reserved"`
	Available        resource.Values    `json:"available"`
	Deficit          resource.Values    `json:"deficit"`
	Status           string             `json:"status"`
	Tree             string             `json:"tree"`
	Classes          []string           `json:"classes"`
	Class            string             `json:"class"`
	Start            int                `json:"start"`
	AscendancyPoints int                `json:"ascendancyPoints,omitempty"`
	Points           int                `json:"points"`
	Nodes            []Node             `json:"nodes"`
	Modifiers        modifier.List      `json:"modifiers"`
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
	if !p.Base.Values.Valid() || !p.Reserved.Valid() {
		return fmt.Errorf("прибавки к ресурсам и резерв должны быть целыми числами от 0 до 10⁹")
	}
	b := p.Base
	if !inRange(0, 100, b.ShieldBlock) {
		return fmt.Errorf("базовый шанс блока щитом должен быть от 0 до 100")
	}
	if !inRange(0, 1e9, b.Strength, b.Dexterity, b.Intelligence, b.Armour, b.Evasion, b.EnergyShield) {
		return fmt.Errorf("характеристики и базовая защита должны быть от 0 до 10⁹")
	}
	if p.Encounter != nil {
		if err := p.Encounter.Validate(); err != nil {
			return err
		}
	}
	if p.Target != nil {
		if p.Hit == nil {
			return fmt.Errorf("для цели нужно указать параметры попадания")
		}
		if err := p.Target.validate(); err != nil {
			return err
		}
	}
	if p.Hit != nil {
		return p.Hit.validate()
	}
	return nil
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
	if p.Encounter != nil {
		c.flags = p.Encounter.Conditions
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
	if p.Encounter != nil {
		r.conditions = Conditions{}
		maps.Copy(r.conditions, p.Encounter.Conditions)
		r.conditions.Expand()
	}
	if err := t.apply(c, allocated, p.Choices, r); err != nil {
		return nil, err
	}
	if err := r.calculateCharacter(p); err != nil {
		return nil, err
	}
	if err := r.calculateDamage(p); err != nil {
		return nil, err
	}
	r.Matches = t.search(c, allocated, query)
	r.reportClientIssues()
	if len(r.Issues) > 0 {
		r.Status = "partial"
	}
	return r, nil
}

func (r *Result) calculateCharacter(p Plan) error {
	if err := r.calculateResources(p); err != nil {
		return err
	}
	if err := p.Resistances.AddTo(&r.Modifiers, "", "plan.resistances"); err != nil {
		return err
	}
	if err := p.MaxResistances.AddTo(&r.Modifiers, "Max", "plan.maxResistances"); err != nil {
		return err
	}
	level := p.AreaLevel
	if level == 0 {
		level = 1
	}
	values, err := resistance.Calculate(level, &r.Modifiers)
	if err != nil {
		return err
	}
	r.Resistances = values
	r.Budget, err = PointBudget(r.Level, p.Rewards, [4]int{r.Points, 0, 0, r.AscendancyPoints}, r.Modifiers)
	return err
}

func (r *Result) calculateResources(p Plan) error {
	r.Level = p.Level
	if r.Level == 0 {
		r.Level = 1
	}
	if p.Encounter != nil {
		p.Encounter.AddConditions(&r.Modifiers)
	}
	r.totals(p.Base.modifiers())
	p.Base.Values.AddTo(&r.Modifiers, "Bonus", "plan.base")
	p.Reserved.AddTo(&r.Modifiers, "Reserved", "plan.reserved")
	pools, err := resource.Calculate(p.Class, r.Level, r.Totals.Strength, r.Totals.Intelligence, &r.Modifiers)
	if err != nil {
		return err
	}
	r.Totals.Values = resource.Values{Life: pools.Life.Maximum, Mana: pools.Mana.Maximum, Spirit: pools.Spirit.Maximum}
	r.Derived = map[string]float64{"Int": r.Totals.Intelligence, "Dex": r.Totals.Dexterity, "EnergyShield": r.Totals.EnergyShield, "Life": pools.Life.Maximum, "Mana": pools.Mana.Maximum}
	Rates(r.Level, r.Derived, &r.Modifiers)
	r.Reserved = resource.Values{Life: pools.Life.Reserved, Mana: pools.Mana.Reserved, Spirit: pools.Spirit.Reserved}
	r.Available = resource.Values{Life: pools.Life.Available, Mana: pools.Mana.Available, Spirit: pools.Spirit.Available}
	r.Deficit = resource.Values{Life: pools.Life.Deficit, Mana: pools.Mana.Deficit, Spirit: pools.Spirit.Deficit}
	r.Issues = append(r.Issues, pools.Warnings()...)
	return nil
}

func (r *Result) calculateDamage(p Plan) error {
	if p.Hit != nil {
		p.Hit.appendTo(&r.Modifiers)
		hit, err := Estimate(p.Hit.Kind, p.Hit.Element, r.Modifiers)
		if err != nil {
			return err
		}
		r.Hit = hit
	}
	if p.Encounter != nil {
		r.evaluateEncounter(p)
	}
	if p.Target != nil {
		r.evaluateDamage(p)
	}
	return nil
}
