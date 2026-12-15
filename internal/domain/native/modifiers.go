package native

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

var treeEffects = rules.Table("tree")

func (r *Result) addProperties(n Node) {
	source := fmt.Sprintf("tree.%d", n.Position)
	for _, key := range slices.Sorted(maps.Keys(n.Stats)) {
		value := n.Stats[key]
		if key == "choice" {
			key = n.Attribute
			switch key {
			case "travelDamage", "travelDefence", "travelCost":
				stats := map[string]string{"travelDamage": "Damage", "travelDefence": "Armour Evasion EnergyShield", "travelCost": "CostEfficiency"}
				for _, stat := range strings.Fields(stats[key]) {
					r.Modifiers.Add(stat, modifier.Increase, value, source)
				}
				continue
			}
		}
		if key == "" {
			continue
		}
		effect, ok := treeEffects[key]
		if !ok {
			r.Issues = append(r.Issues, fmt.Sprintf("Позиция %d — неизвестное свойство %q", n.Position, key))
			continue
		}
		r.Modifiers.Add(effect.Stat, effect.Kind, value, source)
		r.Stats[key] += value
	}
}

func (a Attributes) modifiers(source string) modifier.List {
	var list modifier.List
	list.Add("Str", modifier.Base, a.Strength, source)
	list.Add("Dex", modifier.Base, a.Dexterity, source)
	list.Add("Int", modifier.Base, a.Intelligence, source)
	return list
}

func (b Base) modifiers() modifier.List {
	const source = "plan.base"
	list := b.Attributes.modifiers(source)
	if b.ShieldBlock > 0 {
		list.Add("ShieldBlock", modifier.Base, b.ShieldBlock, source)
	}
	list.Add("Armour", modifier.Base, b.Armour, source)
	list.Add("Evasion", modifier.Base, b.Evasion, source)
	list.Add("EnergyShield", modifier.Base, b.EnergyShield, source)
	return list
}

// Масштабируем только числовые свойства самого колчана. Отдельная
// прибавка от щита складывается с общей, не усиливая другие слоты.
func (r *Result) itemBonuses() {
	if pct := r.Modifiers.Resolve("QuiverEffect", nil).Increased; pct != 0 {
		for i, m := range r.Modifiers {
			if strings.Contains(m.Source, ".quiver.") && (m.Kind == modifier.Base || m.Kind == modifier.Increase) {
				r.Modifiers[i].Value = math.Trunc(m.Value*(100+pct)) / 100
			}
		}
	}
	if pct := r.Modifiers.Resolve("ShieldDefences", nil).Increased; pct != 0 {
		for _, k := range []string{"Armour", "Evasion", "EnergyShield"} {
			base := r.Modifiers.Resolve("ShieldItem"+k, nil).Base
			if base > 0 {
				r.Modifiers.Add(k+"FromShield", modifier.Base, base*pct/100, "defence.shield")
			}
		}
	}
}

func (r *Result) totals(extra modifier.List) {
	r.Modifiers = append(r.Modifiers, extra...)
	r.shareClientBonuses()
	r.equippedDefences()
	r.itemBonuses()
	r.Modifiers.Add("Evasion", modifier.Base, clientmeta.Evasion(), "client.character")
	r.applySlotShield()
	r.clientBonuses()
	r.hazardDefence(r.Modifiers.Resolve("Int", nil).Apply(0, modifier.Nearest))
	r.DefenceBase = map[string]float64{}
	for _, name := range []string{"Armour", "Evasion", "EnergyShield"} {
		r.DefenceBase[name] = r.Modifiers.Resolve(name, nil).Base
	}
	value := func(stat string) float64 { return r.Modifiers.Resolve(stat, nil).Apply(0, modifier.Exact) }
	attribute := func(stat string) float64 {
		return r.Modifiers.Resolve(stat, nil).Apply(0, modifier.Nearest)
	}
	if ratio := r.Modifiers.Resolve("ArmourFromEvasion", nil); ratio.Known {
		r.Modifiers.Add("Armour", modifier.Base, value("Evasion")*ratio.Base/100, "defence.Evasion")
	}
	armour, evasion := ArmourAndEvasion(r.Modifiers)
	r.Totals = Base{
		Attributes:   Attributes{Strength: attribute("Str"), Dexterity: attribute("Dex"), Intelligence: attribute("Int")},
		Armour:       armour,
		Evasion:      evasion,
		EnergyShield: math.Round(value("EnergyShield") + (value("ShieldFromSlots")+value("EnergyShieldFromShield"))*r.Modifiers.Resolve("EnergyShield", nil).MoreFactor),
	}
}

// ArmourAndEvasion учитывает броню от экипировки и усилений до округления.
// Превращение уклонения в броню применяется к уже округлённым значениям.
func ArmourAndEvasion(mods modifier.List) (float64, float64) {
	value := func(stat string) float64 { return mods.Resolve(stat, nil).Apply(0, modifier.Exact) }
	armour := math.Round(baseArmour(mods) + value("ArmourFromShield")*mods.Resolve("Armour", nil).MoreFactor)
	evasion := math.Round(value("Evasion") + (value("EvasionFromBody")+value("EvasionFromShield"))*mods.Resolve("Evasion", nil).MoreFactor)
	if mods.Resolve("ConvertEvasion", nil).Known {
		return armour + evasion, 0
	}
	return armour, evasion
}

// Прибавка к броне нагрудника складывается с общей, отдельный множитель
// применяется только к доле нагрудника. Его базовая броня уже входит в сумму.
func baseArmour(mods modifier.List) float64 {
	all := mods.Resolve("Armour", nil)
	body := mods.Resolve("BodyArmour", nil)
	base := mods.Resolve("BodyBaseArmour", nil).Base
	other := all.Apply(-base, modifier.Exact)
	body.Increased += all.Increased
	return other + body.Apply(base, modifier.Exact)*all.MoreFactor
}

// Увеличение от конкретного слота складывается с общим увеличением,
// но применяется только к локальному значению щита этого предмета.
func (r *Result) applySlotShield() {
	for _, slot := range []string{"Helmet", "Focus"} {
		base := r.Modifiers.Resolve(slot+"BaseShield", nil).Base
		pct := r.Modifiers.Resolve(slot+"Shield", nil).Increased
		if base > 0 && pct != 0 {
			r.Modifiers.Add("ShieldFromSlots", modifier.Base, base*pct/100, "defence."+slot)
		}
	}
}
