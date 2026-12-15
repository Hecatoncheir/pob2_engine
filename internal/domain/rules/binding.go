package rules

import (
	"fmt"
	"slices"
	"strings"
)

// Binding связывает точное свойство клиента с показателем движка.
type Binding struct {
	Condition string `yaml:"condition,omitempty" json:"condition,omitempty"`
	Group     string `yaml:"group" json:"group"`
	Key       string `yaml:"key" json:"key"`
	Stat      string `yaml:"stat" json:"stat"`
	Kind      string `yaml:"kind" json:"kind"`
	Formula   string `yaml:"formula,omitempty" json:"formula,omitempty"`
	Label     string `yaml:"label,omitempty" json:"label,omitempty"`
}

func (b Binding) id() string {
	if b.Group == "support" {
		return b.Group + ":" + b.Key + ":" + b.Stat
	}
	return b.Group + ":" + b.Key
}

func (b Binding) Apply(v float64) float64 {
	if b.Formula == "" {
		return v
	}
	return Number(b.Formula, v)
}

func validCondition(b Binding) bool {
	if b.Condition == "" {
		return true
	}
	if b.Group == "support" {
		return b.Condition == "bleeding"
	}
	if b.Group != "property" {
		return false
	}
	switch b.Condition {
	case "spear", "sword", "axe", "readyStanceRecently", "twoHandStunRecently", "triggeredRecently", "stunnedEnemyRecently", "enemyDazed",
		"damagingAilment", "!moving", "oneHanded", "animalRecently", "enemyIgnited", "enemyShocked",
		"buriedBlade", "enemyPinned", "enemyElectrocuted", "bleedConsumedRecently", "powerSpentLastEight",
		"withinThreeMetres", "flail", "hasTotem", "!enemyPoisoned", "surrounded":
		return true
	case "enemyBleeding", "holdingShield", "enemyAiling", "withinTwoMetres", "enemyHighAlert", "twoHandedMelee", "hitEnemyRecently":
		return true
	case "dualWielding", "killedRecently", "pinnedRecently", "meleeHitLastEight", "projectileHitLastEight",
		"lowLife", "!notFullLife", "stunnedRecently", "!stunnedRecently", "enemyHeavyStunned":
		return true
	}
	return false
}

func (p *Package) validateBindings() error {
	seen := map[string]bool{}
	for _, b := range p.doc.Bindings {
		if seen[b.id()] || b.Key == "" || strings.TrimSpace(b.Stat) == "" {
			return fmt.Errorf("повтор или пустой ключ %s", b.id())
		}
		seen[b.id()] = true
		if b.Group != "property" && len(strings.Fields(b.Stat)) != 1 {
			return fmt.Errorf("нужен один показатель %s", b.id())
		}
		if (b.Group == "custom" || b.Group == "equipment") && b.Kind != "INC" {
			return fmt.Errorf("ожидается процентное свойство %s", b.id())
		}
		if b.Group == "support" && b.Label == "" {
			return fmt.Errorf("нет подписи %s", b.id())
		}
		if !validCondition(b) {
			return fmt.Errorf("неверное условие %s", b.id())
		}
		if !slices.Contains([]string{"property", "tree", "custom", "equipment", "support"}, b.Group) || !slices.Contains([]string{"BASE", "INC", "MORE"}, b.Kind) {
			return fmt.Errorf("неверный тип %s", b.id())
		}
		if b.Group == "property" && strings.Count(b.Key, "#") != 1 {
			return fmt.Errorf("в шаблоне нужен один # %s", b.id())
		}
		if err := p.bindingFormula(b); err != nil {
			return err
		}
	}
	return nil
}
func (p *Package) bindingFormula(b Binding) error {
	if b.Formula == "" {
		return nil
	}
	r := p.index[b.Formula]
	if (b.Group != "property" && b.Group != "support") || r == nil || !slices.Equal(r.Inputs, []string{"value"}) {
		return fmt.Errorf("нужна формула одного значения для %s", b.id())
	}
	return nil
}
func Table(group string) map[string]Binding {
	m := map[string]Binding{}
	for _, b := range Active().doc.Bindings {
		if b.Group == group {
			m[b.Key] = b
		}
	}
	return m
}
func diffBindings(a, b *Package) []string {
	old := map[string]Binding{}
	for _, v := range a.doc.Bindings {
		old[v.id()] = v
	}
	var diff []string
	for _, v := range b.doc.Bindings {
		if v != old[v.id()] {
			diff = append(diff, v.id())
		}
		delete(old, v.id())
	}
	for k := range old {
		diff = append(diff, k)
	}
	slices.Sort(diff)
	return diff
}

func Group(name string) []Binding {
	var out []Binding
	for _, b := range Active().doc.Bindings {
		if b.Group == name {
			out = append(out, b)
		}
	}
	return out
}
