package native

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Target описывает одну цель. Без порога или заданного шанса поджог
// и шок не выводятся из величины попадания.
type Target struct {
	// Эти свойства появляются в ходе боя и не задаются в профиле.
	OpenWeakness         bool               `json:"-"`
	BreakEffects         ArmourEffects      `json:"-"`
	ExposurePct          float64            `json:"exposurePct,omitempty"`
	ArmourBreakFire      bool               `json:"armourBreakFire,omitempty"`
	ArmourBreakAll       bool               `json:"armourBreakAll,omitempty"`
	ArmourBreakEffectPct float64            `json:"armourBreakEffectPct,omitempty"`
	Armour               float64            `json:"armour,omitempty"`
	BrokenArmour         bool               `json:"brokenArmour,omitempty"`
	SunderedArmour       bool               `json:"sunderedArmour,omitempty"`
	Resist               map[string]float64 `json:"resist,omitempty"`
	Chance               map[string]float64 `json:"chance,omitempty"`
	Threshold            float64            `json:"threshold,omitempty"`
	Withered             float64            `json:"withered,omitempty"`
	HitsPerUse           float64            `json:"hitsPerUse,omitempty"`
	Moving               bool               `json:"moving,omitempty"`
	Aggravated           bool               `json:"aggravated,omitempty"`
	Shocked              bool               `json:"shocked,omitempty"`
}

func (t Target) validate() error {
	if !inRange(-100, 1e9, t.ArmourBreakEffectPct) || !inRange(0, 1e9, t.Armour) || t.SunderedArmour && !t.BrokenArmour {
		return fmt.Errorf("проверьте броню цели и условия полного разрушения")
	}
	if !inRange(0, clientmeta.Ailments().WitherLimit, t.Withered) || t.Withered != math.Trunc(t.Withered) {
		return fmt.Errorf("недопустимое число эффектов истощения")
	}
	if t.Threshold != 0 && !inRange(1, 1e12, t.Threshold) {
		return fmt.Errorf("недопустимый порог состояний")
	}
	if t.HitsPerUse != 0 && !inRange(1, 100, t.HitsPerUse) {
		return fmt.Errorf("недопустимое число попаданий за применение")
	}
	return t.validateTypes()
}

func (t Target) validateTypes() error {
	for key, n := range t.Resist {
		if !slices.Contains(hitTypes[:], key) || !inRange(-100, 100, n) || key == "Physical" && n < 0 {
			return fmt.Errorf("недопустимое снижение урона %q", key)
		}
	}
	for key, n := range t.Chance {
		if !slices.Contains([]string{"Ignite", "Shock", "Poison", "Bleed"}, key) || !inRange(0, 100, n) {
			return fmt.Errorf("недопустимый шанс состояния %q", key)
		}
	}
	return nil
}

func (r *Result) evaluateDamage(p Plan) {
	s := r.Derived
	element := p.Hit.Element
	s[strings.ToUpper(element[:1])+element[1:]+"Average"] = r.Hit.Average
	s["CritChance"], s["CritBonus"] = r.Hit.CritChance, r.Hit.CritBonus
	s["UsesPerSecond"] = r.Hit.Rate
	if _, ok := s["HitDPS"]; !ok {
		s["HitDPS"] = r.Hit.DPS
	}
	d := SkillDamage{Target: *p.Target, Stats: s, Mods: r.Modifiers}
	d.Calculate(r.Hit.Rate, s)
	r.Issues = append(r.Issues, "Оценка DPS по одной цели при равномерных применениях. Без порога цели шок и поджог от величины попадания не оцениваются.")
}
