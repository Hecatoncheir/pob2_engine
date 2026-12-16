package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestSmeltingNeedsFullBreak(t *testing.T) {
	w, m := breakerBuild(t, "UruksSmelting")
	m.Config["enemyArmour"] = build.ConfigValue{Value: "430"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SmeltingPhysicalTakenPct": 5, "ArmourBreakCount": 1})
	if v := r.Stats["SmeltingMeanTakenPct"]; v <= 0 || v >= 5 {
		t.Fatal("плавка не должна действовать до разрушения брони", v)
	}
	assertDamageBins(t, r.CombatLog)
	m.Config["enemyArmour"] = build.ConfigValue{Value: "100000"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"ArmourBreakCount": 0})
}

func TestBreakSourceAndSmeltingCap(t *testing.T) {
	a := &armourEvents{base: 100, left: 100, trackMinions: true}
	f := fight{armour: a}
	g := &damageGroup{}
	b := &g.armour
	b.duration, b.smelting, b.cold = 2, 5, true
	f.applyBreak(g, 100)
	f.applyBreak(g, 100)
	if !a.effects.Cold || a.effects.Lightning || a.effects.SmeltingPct != 5 {
		t.Fatal(a.effects)
	}
	b.cold = false
	for i := 1; i < 6; i++ {
		f.now = float64(2 * i)
		a.advance(f.now)
		f.applyBreak(g, 100)
	}
	a.advance(12)
	if a.effects.Cold || a.effects.SmeltingPct != 20 || a.broken || a.breaks != 6 {
		t.Fatal(a)
	}
}

func TestBreakOnImmobiliseAndCrush(t *testing.T) {
	a := &armourEvents{base: 100, left: 100, trackMinions: true}
	f := fight{armour: a}
	g := &damageGroup{}
	b := &g.armour
	b.duration, b.immobilise, b.cold, b.lightning = 15, .5, true, true
	f.immobiliseBreak(g, true)
	if a.broken || a.left != 50 {
		t.Fatal(a)
	}
	f.now = 2
	f.immobiliseBreak(g, false)
	if !a.broken || !a.effects.Cold || !a.effects.Lightning {
		t.Fatal(a)
	}
	b.crush, b.crushMS, b.mult = .1, 8000, 1
	d := native.SkillDamage{}
	if n := f.supportBreak(b, d, 1, 100); n != 0 {
		t.Fatal(n)
	}
	a.record(f.now)
	f.now = 3
	if n := f.supportBreak(&armourStrike{breakSupport: breakSupport{mult: 1}}, d, 1, 100); n != 10 {
		t.Fatal(n)
	}
	a.advance(10)
	g.minions = a
	if !g.targetAt(9).BreakEffects.Crushed || g.targetAt(10).BreakEffects.Crushed {
		t.Fatal(a.history)
	}
}

func TestTumultConsumesOnUse(t *testing.T) {
	a := &armourEvents{base: 100, left: 100}
	f := fight{armour: a}
	f.charges.pools[frenzy].current = 1
	g := &damageGroup{}
	g.armour.frenzy = .5
	f.spendForBreak(g)
	for range 2 {
		if v := f.supportBreak(&g.armour, g.damage, 1, 40); v != 20 {
			t.Fatal(v)
		}
	}
	f.spendForBreak(g)
	if v := f.supportBreak(&g.armour, g.damage, 1, 40); v != 0 || a.frenzyLoss != 40 {
		t.Fatal(v, a.frenzyLoss)
	}
}

func TestArmourEffectsStaySeparate(t *testing.T) {
	target := native.Target{BrokenArmour: true, BreakEffects: native.ArmourEffects{SmeltingPct: 5, Crushed: true, Cold: true}}
	d := native.SkillDamage{Target: target, Stats: map[string]float64{"PhysicalAverage": 100, "ColdAverage": 100, "LightningAverage": 100, "FireAverage": 100}}
	// Полное разрушение даёт 25% в снимке 27398086. Только физический урон получает ещё 5% плавки.
	if got := d.BreakParts().Total(); math.Abs(got-(115*.30+100*.25)) > 1e-8 {
		t.Fatal(got)
	}
	d.Target.BrokenArmour = false
	if got := d.BreakParts().Total(); math.Abs(got-115*.05) > 1e-8 {
		t.Fatal(got)
	}
}
