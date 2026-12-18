package resource

import (
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// Rule содержит признаки активного умения и особые правила из таблиц GGG.
type Rule struct {
	Tags                                            []string
	PerCurse, PerBanner, LifePerSpirit, FreeMinions int
}

func Skill(id string) Rule { return client.Rules[id] }

func (r Rule) Has(tag string) bool { return slices.Contains(r.Tags, tag) }

// Стоимость вложенного знамени или проклятия задаёт основное умение.
func (r Rule) Cost(id string, level int) (int, error) {
	other := Skill(id)
	switch {
	case r.PerBanner > 0 && other.Has("Banner"):
		return r.PerBanner, nil
	case r.PerCurse > 0 && other.Has("AppliesCurse"):
		return r.PerCurse, nil
	}
	return Reservation(id, level)
}

// Reserve округляет стоимость группы после учёта поддержек. Введённый
// отдельно резерв уже выражен в итоговых единицах.
func (r Rule) Reserve(mods *modifier.List, costs modifier.List, source string) error {
	cost := costs.Resolve("SpiritCost", nil).Apply(0, modifier.Exact)
	if cost == 0 {
		return nil
	}
	if r.Has("Persistent") && r.Has("Buff") {
		cost = mods.Resolve("PersistentBuffCost", nil).Apply(cost, modifier.Exact)
	}
	*mods = append(*mods, costs...)
	if conversion := costs.Resolve("LifePerSpirit", nil); conversion.Known {
		mods.Add("LifeReservedPer10000", modifier.Base, cost*conversion.Base, source)
		return nil
	}
	scope := modifier.Scope{"NonMinion": !r.Has("Minion")}
	for _, tag := range r.Tags {
		scope[tag] = true
	}
	efficiency := mods.Resolve("SpiritEfficiency", scope).Apply(100, modifier.Exact) - 100
	if efficiency <= -100 {
		return fmt.Errorf("эффективность резервирования духа должна быть выше −100%%")
	}
	mods.Add("SpiritReserved", modifier.Base, rules.Number("spirit_cost", cost, efficiency), source)
	return nil
}
