package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func trapModel(t *testing.T, names ...string) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = []baseItem{{Name: "Clay Trap", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/Traps/FourTrap2", Weapon: [4]int{100, 100, 500, 1000}}}}
	m.Items = []build.Item{{ID: 1, Raw: "Clay Trap"}}
	m.Slots = map[string]int{"Weapon 1": 1}
	m.Config = map[string]build.ConfigValue{"useEnemyArmour": {Value: "false"}, "hitChance": {Value: "100"}, "critChance": {Value: "0"}, "rotationSeconds": {Value: "2"}}
	m.Groups = nil
	for _, name := range names {
		g := rotationGem("SkillGem"+name, 1)
		w.Gems = append(w.Gems, gem{ID: g.ID})
		m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{g}})
	}
	return w, m
}

func TestLinkedConditions(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap")
	// Три применения в запасе, по 70 урона. Сам бросок не наносит урон.
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Uses": 3, "AverageDamage": 70, "FullHitDPS": 105, "FrozenExplosions": 0})
	m.Config["enemyFrozen"] = build.ConfigValue{Value: "true"}
	m.Config["enemyColdResist"] = build.ConfigValue{Value: "20"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FrozenExplosions": 3, "FullHitDPS": 405})
	m.Config["enemyIgnited"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FireExplosions": 3, "FullHitDPS": 525})
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullHitDPS": 0, "FrozenExplosions": 0, "FireExplosions": 0})
}

func TestLinkedSupportAndItem(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap")
	m.Items[0].Raw += "\nAdds 10 to 30 Cold Damage\nAdds 10 to 30 Lightning Damage\n100% of Lightning Damage Converted to Cold Damage"
	group := &m.Groups[0]
	group.Gems = append(group.Gems, rotationGem("SupportGemConcentratedEffect", 1))
	checkValues(t, modelResult(t, w, m), map[string]float64{"ColdAverage": 36.4, "PhysicalAverage": 91, "TrapAreaPct": -50})
	group.Gems[1].Enabled = false
	checkValues(t, modelResult(t, w, m), map[string]float64{"ColdAverage": 28, "PhysicalAverage": 70})
}

func TestLinkedTimeline(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap", "FreezingTrap", "AscendancyDartTraps")
	infiltrator(&m, 38263)
	m.Config["freezeThreshold"] = build.ConfigValue{Value: "100"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FreezeCount": 2, "FrozenExplosions": 2, "Group3TriggeredCasts": 4, "Group1Uses": 2, "Group2Uses": 2})
	m.Groups[1].ExcludeFromDPS = true
	checkValues(t, modelResult(t, w, m), map[string]float64{"FrozenExplosions": 0, "Group3TriggeredCasts": 3})
	m.Groups[0].ExcludeFromDPS = true
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group3TriggeredCasts": 0, "FullDPS": 0})
}

func TestDelayedAndCharges(t *testing.T) {
	w, m := trapModel(t, "FreezingTrap")
	m.Config["trapSecondaryHits"] = build.ConfigValue{Value: "100"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	// В следующие полсекунды успевают ровно три волны с интервалом 150 мс.
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Uses": 2, "SecondaryHits": 3, "FullHitDPS": 130})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "7"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Uses": 3, "SecondaryHits": 15})
	m.Config["initialMana"] = build.ConfigValue{Value: "0"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Uses": 0, "FullDPS": 0, "RotationManaSpent": 0})
}

func TestTrapQualityAndSecondaryLimit(t *testing.T) {
	w, m := trapModel(t, "FreezingTrap")
	m.Groups[0].Gems[0].Quality = 20
	m.Config["trapSecondaryHits"] = build.ConfigValue{Value: "100"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"SecondaryCount": 8, "SecondaryHits": 14})
	m.Groups[0].Gems = append(m.Groups[0].Gems, rotationGem("SupportGemElementalFocus", 1))
	m.Config["freezeThreshold"] = build.ConfigValue{Value: "1"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FreezeCount": 0})
}

func TestTrapNeedsActiveWeapon(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap")
	m.WeaponSet = 2
	r := modelResult(t, w, m)
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Урон без активного оружия")
	}
}
