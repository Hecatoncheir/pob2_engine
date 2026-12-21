package native

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestSmithNeighbours(t *testing.T) {
	for _, tc := range []struct {
		ids                  []int
		body                 bool
		armour, life, spirit float64
	}{
		{[]int{9988}, false, 0, 0, 0},
		{[]int{9988, 60913, 22908}, false, 400, 0, 0},
		{[]int{60913, 22908, 9988}, true, 400, 15, 30},
	} {
		var mods modifier.List
		if tc.body {
			mods.Add("BodyEquipped", modifier.Base, 1, "item.1.Body Armour")
		}
		r, err := Allocated("Warrior", 3, tc.ids, nil, mods)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Issues) > 0 || r.Totals.Armour != tc.armour || r.Modifiers.Resolve("Life", nil).Increased != tc.life || r.Modifiers.Resolve("Spirit", nil).Increased != tc.spirit {
			t.Errorf("узлы %v, итоги %+v, ошибки %v, свойства %v", tc.ids, r.Totals, r.Issues, r.Modifiers)
		}
	}
}

func TestEquipmentConversion(t *testing.T) {
	var r Result
	for k, v := range map[string]float64{"NoEquipmentSpirit": 1, "BodyBaseEnergyShield": 23, "BodyBaseEvasion": 59, "SpiritPerBodyES": 8, "SpiritPerBodyEvasion": 20, "OuterBaseEvasion": 100, "DoubleOuterEvasion": 1, "HalfBodyEvasion": 1} {
		r.Modifiers.Add(k, modifier.Base, v, "test")
	}
	r.Modifiers.Add("SpiritBonus", modifier.Base, 123, "item.1.Weapon 1.base")
	r.Modifiers.Add("SpiritBonus", modifier.Base, 4, "tree.1")
	r.Modifiers.Add("Evasion", modifier.Base, 159, "test")
	r.equippedDefences()
	if r.Modifiers.Resolve("SpiritBonus", nil).Base != 8 || r.Modifiers.Resolve("Evasion", nil).Base != 229.5 {
		t.Fatal(r.Modifiers)
	}
}

func TestClampedHitsAndExcess(t *testing.T) {
	s := map[string]float64{"Accuracy": 1200, "EnemyEvasion": 100}
	var mods modifier.List
	mods.Add("ExcessAccuracyCrit", modifier.Base, 25, "test")
	if (Encounter{}).AttackChance(s, mods) != 100 || s["UncappedHitChance"] != 122 || s["ExcessAccuracyBonus"] != 5.5 {
		t.Fatal(s)
	}
}

func TestCriticalIgnoresOnlyPositiveElemental(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"CritChance": 50, "CritBonus": 100}, Target: Target{Resist: map[string]float64{"Cold": 60, "Fire": -20, "Chaos": 50}}}
	d.Mods.Add("CritIgnorePositive", modifier.Base, 1, "tree")
	if math.Abs(d.mitigation("Cold", true)-.8) > 1e-9 || d.mitigation("Fire", true) != 1.2 || d.mitigation("Chaos", true) != .5 || d.mitigation("Cold", false) != .4 {
		t.Fatal("неверное сопротивление")
	}
}

func TestPoisonAndShockLimits(t *testing.T) {
	if math.Abs(expectedStacks(5, .5, 4)-2.46875) > 1e-9 || expectedStacks(100, 1, 4) != 4 {
		t.Fatal("предел числа состояний")
	}
	d := SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100, "LightningAverage": 100}, Target: Target{Chance: map[string]float64{"Poison": 100, "Shock": 100}}}
	d.Mods.Add("ExtraPoison", modifier.Base, 1, "tree")
	d.Mods.Add("DoublePoison", modifier.Base, 1, "tree")
	d.Mods.Add("ShockLimit", modifier.Base, 2, "tree")
	s := map[string]float64{}
	d.Calculate(10, s)
	if s["PoisonStacks"] != 4 || s["ShockStacks"] != 2 {
		t.Fatal(s)
	}
}

func TestGrantAndUnrecognisedLine(t *testing.T) {
	n := Node{passive: passive{Unknown: 2, Lines: []string{"• Grants Skill: <underline>{First}", "• Grants Skill: <underline>{Second}", "Future effect"}}}
	n.readGrants()
	if n.Unknown != 1 || len(n.Granted) != 2 {
		t.Fatal(n)
	}
}

func TestOracleUnlock(t *testing.T) {
	const id = 21218
	if _, err := Lookup("Druid", 2, id); err == nil {
		t.Fatal("Узел Оракула доступен Шаману")
	}
	if _, err := Lookup("Druid", 1, id); err != nil {
		t.Fatal(err)
	}
	if _, err := Path("Druid", 1, nil, id); err == nil {
		t.Fatal("Путь доступен до открытия ветви")
	}
	path, err := Path("Druid", 1, []int{UnseenPath}, id)
	if err != nil || len(path) == 0 || path[len(path)-1] != id {
		t.Fatal(path, err)
	}
	base, _ := official()
	full, _ := oracleTree()
	if len(full.Nodes)-len(base.Nodes) != 176 {
		t.Fatal(len(full.Nodes), len(base.Nodes))
	}
	if _, err := Path("Druid", 1, nil, id); err == nil {
		t.Fatal("Изменилось общее дерево")
	}
}

func TestLethalVenomExpiry(t *testing.T) {
	a := ailment{name: "Poison", normal: 100, normalChance: 1, seconds: 2, magnitude: 1, limit: 1, locked: true, necroticDuration: 16, necroticChance: .5}
	out := map[string]float64{}
	total := a.damage(out, 4, 20, 1)
	if out["PoisonStacks"] != 1 || out["NecroticPoisonStacks"] != 4 || total != 100 {
		t.Fatal(out, total)
	}
	a.normalChance = .5
	a.damage(out, 4, 20, 1)
	if math.Abs(out["PoisonStacks"]-8.0/9) > 1e-8 {
		t.Fatal(out)
	}
}

func TestChoosingProximity(t *testing.T) {
	for _, choice := range []Conditions{nil, {"farProjectiles": true}, {"farProjectiles": false}} {
		r, err := AllocatedWithConditions("Ranger", 1, []int{42416}, nil, nil, choice)
		if err != nil {
			t.Fatal(err)
		}
		near := r.Modifiers.Resolve("ProjectileNear", nil).Known
		far := r.Modifiers.Resolve("ProjectileFar", nil).Known
		if choice == nil {
			if near || far || len(r.Nodes[0].Missing) == 0 {
				t.Fatal(r.Nodes)
			}
		} else if near == far || far != choice["farProjectiles"] {
			t.Fatal(r.Nodes)
		}
	}
}

func TestOracleOverview(t *testing.T) {
	before, err := Overview("Druid", 1)
	if err != nil {
		t.Fatal(err)
	}
	after, err := Conditions{}.Overview("Druid", 1, []int{UnseenPath}, nil)
	if err != nil || len(after)-len(before) != 176 {
		t.Fatal(len(before), len(after), err)
	}
}
