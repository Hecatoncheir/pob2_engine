package native

import (
	"testing"
)

func TestPassiveClientAmounts(t *testing.T) {
	check := func(name string, asc, id int, flags Conditions, want map[string]float64) {
		t.Helper()
		tree, err := characterTree(name, asc)
		if err != nil {
			t.Fatal(err)
		}
		c, err := tree.character(name, asc)
		if err != nil {
			t.Fatal(err)
		}
		n := auditNode(t, tree, c, id, flags)
		if len(n.Mods) != len(want) {
			t.Errorf("%d получено %v, ожидалось %v", id, n.Mods, want)
		}
		for _, m := range n.Mods {
			if v, ok := want[m.Stat]; !ok || v != m.Value {
				t.Errorf("%d %v, ожидалось %v", id, m, want)
			}
		}
	}
	type values = map[string]float64
	check("Druid", 1, 45329, Conditions{"hazardSkill": true}, values{"HazardDuration": 30, "HazardDamagePerSecond": 25})
	check("Druid", 1, 45329, Conditions{"hazardSkill": false}, values{"HazardDuration": 30})
	check("Druid", 1, 6229, Conditions{"oneHanded": true, "oneHandedMelee": true}, values{"CritBonus": 30, "MeleeRange": .2})
	check("Druid", 1, 10048, Conditions{"twoHanded": true, "twoHandedMelee": true}, values{"CritBonus.attack": 30, "MeleeRange": .3})
	stationary := Conditions{"moving": false}
	check("Druid", 1, 34340, nil, values{"LifeRegenPct": .5, "AllyRegenFromLife": 1})
	check("Druid", 1, 35849, stationary, values{"LifeRegenPct": .5, "LifeRegenRate": 40})
	check("Druid", 1, 35849, Conditions{"moving": true}, values{"LifeRegenPct": .5})
	check("Druid", 1, 52880, nil, values{"LifeRegenPct": 1, "CorruptedBloodRemovalPct": 2})
	check("Druid", 1, 58215, nil, values{"LifeRegenPct": 1, "SurgeLifeInstead": 1})
	check("Shadow", 1, 25344, nil, values{"StealthDetection": -15})
	check("Druid", 1, 45244, nil, values{"LifeFlaskRegen": 1.0 / 3})
	check("Druid", 1, 6088, Conditions{"enemyPoisoned": false}, values{"PoisonChance": 50, "PoisonMagnitude": 30})
	check("Druid", 1, 6088, Conditions{"enemyPoisoned": true}, nil)
	check("Druid", 1, 3281, nil, values{"SpellPerTenStrength": 2})
	check("Druid", 1, 64239, nil, values{"AddedMin.lightning": 1, "AddedMax.lightning": 37})
	check("Druid", 1, 1887, stationary, values{"Armour": 30})
	check("Druid", 1, 1887, Conditions{"moving": true}, nil)
	check("Druid", 1, 8723, Conditions{"shocked": true, "ignited": true, "frozen": true}, values{"StunThreshold": 21, "ElementalAilmentThreshold": 21, "Armour": 500, "LifeRegenRate": 30, "ManaRegenRate": 30})
	check("Druid", 1, 51850, nil, values{"ChaosResist": 8, "ChaosArmour": 20})
	check("Duelist", 2, 60949, nil, values{"GloryPerSecond": .5})
	check("Duelist", 2, 62406, nil, values{"GloryPerSecond": .5})
}
