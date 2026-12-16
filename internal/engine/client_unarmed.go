package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Клиент 27353744. FlatPhysicalDamageValues, по уровню камня от 1 до 40.
var unarmedPhysical = [...][2]float64{
	{11, 17}, {18, 27}, {27, 41}, {37, 55}, {47, 70},
	{57, 86}, {67, 100}, {78, 117}, {88, 132}, {99, 148},
	{109, 164}, {114, 171}, {118, 177}, {128, 192}, {138, 207},
	{146, 219}, {155, 233}, {164, 245}, {172, 258}, {180, 270},
	{187, 281}, {194, 291}, {200, 300}, {207, 310}, {213, 320},
	{219, 329}, {226, 339}, {232, 348}, {239, 358}, {245, 367},
	{251, 377}, {258, 387}, {264, 396}, {270, 405}, {276, 415},
	{283, 424}, {289, 434}, {295, 443}, {302, 452}, {308, 462},
}

// Characters (606 мс), Character.ot (500 сотых процента).
func hollowPalm(m build.Model, r *calculation.Result, level int) (weaponStats, bool) {
	if level < 1 || level > len(unarmedPhysical) || !earlyPassives(m).Resolve("UnarmedStaff", nil).Known {
		return weaponStats{}, false
	}
	base := func(k string) float64 { return r.Modifiers.Resolve(k, nil).Base }
	evade := base("BodyBaseEvasion") + base("OuterBaseEvasion")
	shield := base("BodyBaseEnergyShield") + base("BootsItemES") + base("HelmetItemES") + base("GlovesItemES")
	r.Modifiers.Add("Speed.attack", modifier.More, math.Floor(evade/75), "tree.hollowPalm")
	v := unarmedPhysical[level-1]
	return weaponStats{Min: v[0], Max: v[1], Speed: 1000. / 606, Crit: 5 + math.Floor(shield/10)/10}, true
}

// Снимок 27398086. Characters, строка 672 байта, поля 40/44/48 —
// период в мс и границы урона. Character.ot задаёт 500 сотых процента.
func unarmedBase(m build.Model, r *calculation.Result, level int) (weaponStats, bool) {
	if w, ok := hollowPalm(m, r, level); ok {
		return w, true
	}
	w := weaponStats{Min: 2, Speed: 1000. / 606, Crit: 5}
	switch m.Class {
	case "Marauder", "Warrior":
		w.Max = 8
	case "Duelist", "Mercenary", "Templar", "Druid":
		w.Max = 6
	case "Witch", "Sorceress", "Ranger", "Huntress", "Shadow", "Monk":
		w.Max = 5
	default:
		return weaponStats{}, false
	}
	return w, true
}
