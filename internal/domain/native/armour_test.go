package native

import (
	"math"
	"testing"
)

func TestTargetArmourPerHit(t *testing.T) {
	target := Target{Armour: 1000}
	// Половина ударов по 100, остальные по 200. Броня поглощает
	// соответственно 50 и 66 2/3 единицы до усреднения.
	want := (50.0 + 200*2.0/3) / 2
	if got := target.PhysicalHit(150, 50, 100); math.Abs(got-want) > 1e-8 {
		t.Fatal(got)
	}
	d := SkillDamage{Target: target, Stats: map[string]float64{"PhysicalAverage": 150, "CritChance": 50, "CritBonus": 100, "HitChance": 50}}
	d.Target.HitsPerUse = 2
	out := map[string]float64{}
	d.Calculate(1, out)
	expectStats(t, out, map[string]float64{"TotalDPS": want})
	src := LeechSource{Physical: 10, Amount: 1}
	if v := d.LeechHit(src, 0); math.Abs(v-want*.75*.1) > 1e-8 {
		t.Fatal(v)
	}
	target.Resist = map[string]float64{"Physical": 0}
	if target.PhysicalHit(150, 50, 100) != 150 {
		t.Fatal("Ручной ноль заменяет защиту бронёй")
	}
}

func TestArmourBreakAffectsOnlyPhysicalHits(t *testing.T) {
	d := SkillDamage{Target: Target{Chance: map[string]float64{"Bleed": 100, "Poison": 100}, Shocked: true}, Stats: map[string]float64{"PhysicalAverage": 100, "FireAverage": 100}}
	base, out := map[string]float64{}, map[string]float64{}
	d.Calculate(1, base)
	if base["BleedDPS"] == 0 || base["PoisonDPS"] == 0 {
		t.Fatal(base)
	}
	d.Target.BrokenArmour, d.Target.SunderedArmour = true, true
	d.Calculate(1, out)
	expectStats(t, out, map[string]float64{"EffectiveHitDPS": 290, "BleedDPS": base["BleedDPS"], "PoisonDPS": base["PoisonDPS"]})
	for _, sample := range []struct {
		elemental bool
		want      float64
	}{{false, 17}, {true, 12}} {
		got := d.LeechHit(LeechSource{Physical: 10, Elemental: sample.elemental, Amount: 1}, 0)
		if math.Abs(got-sample.want) > 1e-8 {
			t.Fatal(got)
		}
	}
}

func TestArmourConditions(t *testing.T) {
	for _, target := range []Target{{Armour: -1}, {Armour: math.NaN()}, {Armour: 1e10}, {SunderedArmour: true}} {
		if target.validate() == nil {
			t.Errorf("Недопустимое условие %+v", target)
		}
	}
}

func TestFixedPhysicalNotScaledByCrit(t *testing.T) {
	d := SkillDamage{Target: Target{Armour: 1000}, Stats: map[string]float64{"PhysicalAverage": 150, "CritChance": 50, "CritBonus": 100}}
	d.AddFixedPhysical(100)
	// 100 + 100 и 200 + 100 до брони.
	want := (200*2.0/3 + 300*.75) / 2
	if actual := d.Calculate(1, nil).Hits; math.Abs(actual-want) > 1e-8 {
		t.Fatal(actual, want)
	}
	if value := d.LeechHit(LeechSource{All: 10, Amount: 1}, 0); math.Abs(value-want/10) > 1e-8 {
		t.Fatal(value, want)
	}
}

func TestArmourBreakDamageTypes(t *testing.T) {
	d := SkillDamage{Target: Target{BrokenArmour: true, ArmourBreakEffectPct: 20, Resist: map[string]float64{"Fire": 50}}, Stats: map[string]float64{"PhysicalAverage": 100, "FireAverage": 100, "ChaosAverage": 50}}
	for _, v := range []struct {
		fire, all bool
		want      float64
	}{{false, false, 230}, {true, false, 245}, {true, true, 260}} {
		d.Target.ArmourBreakFire, d.Target.ArmourBreakAll = v.fire, v.all
		out := map[string]float64{}
		d.Calculate(1, out)
		expectStats(t, out, map[string]float64{"EffectiveHitDPS": v.want})
		if d.DamageOnHit() != v.want || math.Abs(d.LeechHit(LeechSource{All: 10, Amount: 1}, 0)-v.want/10) > 1e-8 {
			t.Fatal(v, d.DamageOnHit())
		}
	}
}

func TestArmourBreakPassives(t *testing.T) {
	r := passives(t, Conditions{"enemyBrokenArmour": true}, 25300, 22626, 2511, 28542, 15892)
	for k, n := range map[string]float64{"ArmourBreak": 20, "CritBonus": 40, "ArmourBreakDuration": 100, "ArmourBreakEffect": 15, "Damage": 20} {
		if v := r.Modifiers.Resolve(k, nil).Increased; v != n {
			t.Errorf("%s = %g, ожидалось %g", k, v, n)
		}
	}
	if r.Modifiers.Resolve("ArmourBreakFire", nil).Base != 1 {
		t.Error("Нет свойства узла 28542")
	}
	r = passives(t, Conditions{"enemyBrokenArmour": false}, 2511, 15892)
	if r.Modifiers.Resolve("CritBonus", nil).Increased != 0 || r.Modifiers.Resolve("Damage", nil).Increased != 0 {
		t.Fatal("Условные свойства сработали до полного разрушения")
	}
}
