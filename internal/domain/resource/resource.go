package resource

import (
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type Pool struct {
	Maximum   float64 `json:"maximum"`
	Reserved  float64 `json:"reserved"`
	Available float64 `json:"available"`
	Deficit   float64 `json:"deficit"`
}

type Pools struct {
	Life   Pool `json:"life"`
	Mana   Pool `json:"mana"`
	Spirit Pool `json:"spirit"`
}

// Values задаёт плоские прибавки или фиксированный резерв плана.
type Values struct {
	Life   float64 `json:"life"`
	Mana   float64 `json:"mana"`
	Spirit float64 `json:"spirit"`
}

func (v Values) AddTo(list *modifier.List, suffix, source string) {
	list.Add("Life"+suffix, modifier.Base, v.Life, source)
	list.Add("Mana"+suffix, modifier.Base, v.Mana, source)
	list.Add("Spirit"+suffix, modifier.Base, v.Spirit, source)
}

func (v Values) Valid() bool {
	for _, n := range []float64{v.Life, v.Mana, v.Spirit} {
		if n < 0 || n > 1e9 || math.Trunc(n) != n {
			return false
		}
	}
	return true
}

// Calculate добавляет производные свойства в журнал текущего расчёта.
// Для бонусов за максимум здоровья важен порядок расчёта ресурсов.
func Calculate(class string, level int, strength, intelligence float64, list *modifier.List) (Pools, error) {
	b, ok := client.Classes[class]
	if !ok || level < 1 || level > 100 {
		return Pools{}, fmt.Errorf("для расчёта ресурсов нужны известный класс и уровень от 1 до 100")
	}
	factor := list.Resolve("InherentBonus", nil).Apply(1, modifier.Exact)
	list.Add("Life", modifier.Base, b.Life, "class."+class)
	list.Add("Mana", modifier.Base, b.Mana, "class."+class)
	list.Add("Life", modifier.Base, rules.Number("life_from_level", client.LifePerLevel, float64(level)), "level")
	list.Add("Mana", modifier.Base, rules.Number("mana_from_level", client.ManaPerLevel, float64(level)), "level")
	strengthFactor := factor
	if list.Resolve("GiantsBlood", nil).Known {
		strengthFactor *= .5
	}
	list.Add("Life", modifier.Base, rules.Number("life_from_strength", client.LifePerStrength, strength)*strengthFactor, "attribute.Str")
	list.Add("Mana", modifier.Base, rules.Number("mana_from_intelligence", client.ManaPerIntelligence, intelligence)*factor, "attribute.Int")

	life := maximum(*list, "Life")
	if pct := list.Resolve("ConvertLifeToES", nil).Base; pct > 0 {
		converted := math.Floor(life * min(100, pct) / 100)
		list.Add("ConvertedShield", modifier.Base, converted, "tree.lifeConversion")
		life -= converted
	}
	if step := list.Resolve("ShieldPerLife", nil).Base; step > 0 {
		list.Add("ConvertedShield", modifier.Base, math.Floor(life/step), "tree.shieldPerLife")
	}
	if err := addFromLife(list, life); err != nil {
		return Pools{}, err
	}
	mana, spirit := maximum(*list, "Mana"), maximum(*list, "Spirit")
	if list.Resolve("Nightguard", nil).Known {
		spirit = 0
	}
	if list.Resolve("BloodMagic", nil).Known {
		mana = 0
		list.Add("LifeInstead", modifier.Base, 100, "tree.bloodMagic")
	}
	if !finite(life, mana, spirit) {
		return Pools{}, fmt.Errorf("недопустимый максимум ресурса")
	}
	return Pools{
		Life: balance(*list, "Life", life), Mana: balance(*list, "Mana", mana), Spirit: balance(*list, "Spirit", spirit),
	}, nil
}

func maximum(list modifier.List, name string) float64 {
	if override := list.Resolve(name+"Override", nil); override.Known {
		return override.Base
	}
	bonus := list.Resolve(name+"Bonus", nil).Base
	return rules.Number("pool_max", list.Resolve(name, nil).Apply(bonus, modifier.Nearest))
}

func finite(values ...float64) bool {
	for _, v := range values {
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return false
		}
	}
	return true
}

func addFromLife(list *modifier.List, life float64) error {
	for _, m := range *list {
		if (m.Stat == "ManaPerLife" || m.Stat == "SpiritPerLife") && m.Value <= 0 {
			return fmt.Errorf("нужен положительный шаг бонуса от здоровья")
		}
		switch m.Stat {
		case "ManaPerLife":
			list.Add("Mana", modifier.Base, rules.Number("per_life", life, m.Value), m.Source)
		case "SpiritPerLife":
			list.Add("Spirit", modifier.Base, rules.Number("per_life", life, m.Value), m.Source)
		}
	}
	return nil
}

func balance(list modifier.List, name string, maximum float64) Pool {
	reserved := list.Resolve(name+"Reserved", nil).Base
	for _, m := range list {
		switch m.Stat {
		case name + "ReservedPct":
			reserved += rules.Number("reservation", maximum, m.Value, 100)
		case name + "ReservedPer10000":
			reserved += rules.Number("reservation", maximum, m.Value, 10000)
		}
	}
	return Pool{Maximum: maximum, Reserved: reserved, Available: rules.Number("available", maximum, reserved), Deficit: rules.Number("deficit", maximum, reserved)}
}

func (r Pools) Warnings() []string {
	var warnings []string
	for _, entry := range []struct {
		name string
		pool Pool
	}{{"Здоровье", r.Life}, {"Мана", r.Mana}, {"Дух", r.Spirit}} {
		if entry.pool.Deficit > 0 {
			warnings = append(warnings, fmt.Sprintf("%s — для резерва требуется %.0f из %.0f. Не хватает %.0f.", entry.name, entry.pool.Reserved, entry.pool.Maximum, entry.pool.Deficit))
		}
	}
	return warnings
}
