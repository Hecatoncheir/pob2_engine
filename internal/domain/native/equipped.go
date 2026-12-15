package native

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Считаем соседей в выбранном наборе целиком, независимо от порядка обхода.
func (t *tree) connectedArmour(n *Node, allocated []int, r *Result) {
	if n.Unknown < 1 || !slices.Contains(n.Lines, "+200 to Armour for each Connected Notable Passive Skill Allocated") {
		return
	}
	count := 0
	for _, id := range t.Nodes[n.Position].Edges {
		if t.Nodes[id].Kind == "AscendNotable" && slices.Contains(allocated, id) {
			count++
		}
	}
	n.Unknown--
	r.Modifiers.Add("Armour", modifier.Base, float64(count)*200, fmt.Sprintf("tree.%d", n.Position))
}

// Свойства нагрудника не действуют при пустом или недопустимом слоте.
// Запрет духа не затрагивает дерево и награды за кампанию.
func (r *Result) equippedDefences() {
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	r.applyBodyBonuses()
	if base("NoEquipmentSpirit") > 0 {
		r.Modifiers = slices.DeleteFunc(r.Modifiers, func(v modifier.Modifier) bool {
			return (v.Stat == "SpiritBonus" || v.Stat == "Spirit") && strings.HasPrefix(v.Source, "item.")
		})
	}
	for _, v := range []struct{ step, slot string }{{"SpiritPerBodyES", "BodyBaseEnergyShield"}, {"SpiritPerBodyEvasion", "BodyBaseEvasion"}} {
		if step := base(v.step); step > 0 {
			r.Modifiers.Add("SpiritBonus", modifier.Base, math.Floor(base(v.slot)/step), "defence."+v.step)
		}
	}
	r.convertArmour()
}

func (r *Result) convertArmour() {
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	if value := base("BootsItemES") * base("ArmourPerBootES"); value != 0 {
		r.Modifiers.Add("Armour", modifier.Base, value, "defence.boots")
	}
	if value := base("HelmetItemES") * base("EvasionPerHelmetES"); value != 0 {
		r.Modifiers.Add("Evasion", modifier.Base, value, "defence.helmet")
	}
	if value := base("OuterBaseEvasion") * base("DoubleOuterEvasion"); value != 0 {
		r.Modifiers.Add("Evasion", modifier.Base, value, "defence.outer")
	}
	if base("HalfBodyEvasion") > 0 {
		r.Modifiers.Add("Evasion", modifier.Base, -base("BodyBaseEvasion")/2, "defence.body")
	}
}

func (r *Result) applyBodyBonuses() {
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	if base("BodyEquipped") > 0 {
		for _, v := range r.Modifiers {
			if stat, ok := strings.CutPrefix(v.Stat, "Body."); ok {
				r.Modifiers.Add(stat, v.Kind, v.Value, v.Source)
			}
		}
	}
}
