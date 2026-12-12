package native

import "fmt"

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
	case "melee", "projectileAttack", "spell", "projectileSpell":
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

func (h Hit) increases(s map[string]float64) (float64, float64) {
	damage := h.IncreasedDamage + s["damage"] + s[h.Element]
	speed := h.IncreasedSpeed + s["skillSpeed"]
	switch h.Element {
	case "cold", "fire", "lightning":
		damage += s["elemental"]
	}
	switch h.Kind {
	case "melee", "projectileAttack":
		damage += s["attack"]
		speed += s["attackSpeed"]
	case "spell", "projectileSpell":
		damage += s["spell"]
		speed += s["castSpeed"]
	}
	switch h.Kind {
	case "melee":
		damage += s["melee"]
	case "projectileAttack", "projectileSpell":
		damage += s["projectile"]
	}
	return damage, speed
}

func (h Hit) calculate(s map[string]float64) *Damage {
	increase, speed := h.increases(s)
	multiplier := 1 + increase/100
	for _, more := range h.MoreDamage {
		multiplier *= 1 + more/100
	}
	avg := (h.Min + h.Max) / 2 * multiplier * (1 + h.CritChance*h.CritBonus/10000)
	rate := (1 + speed/100) / h.Seconds
	return &Damage{
		IncreasedDamage: increase, IncreasedSpeed: speed, Multiplier: multiplier,
		Min: h.Min * multiplier, Max: h.Max * multiplier,
		Average: avg, Rate: rate, DPS: avg * rate,
	}
}

// Estimate рассчитывает одно попадание по уже выбранному дереву.
func (h Hit) Estimate(stats map[string]float64) (*Damage, error) {
	if err := h.validate(); err != nil {
		return nil, err
	}
	return h.calculate(stats), nil
}
