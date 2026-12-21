package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func breakerBuild(t *testing.T, supports ...string) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	m.Level = 90
	m.Config = map[string]build.ConfigValue{"enemyArmour": {Value: "500"}, "critChance": {Value: "0"}, "hitChance": {Value: "100"}}
	skill := rotationGem("SkillGemArmourBreaker", 10)
	m.Groups[0].Gems = []build.Gem{skill}
	w.Gems = []gem{{ID: skill.ID}}
	for _, id := range supports {
		g := rotationGem("SupportGem"+id, 1)
		m.Groups[0].Gems = append(m.Groups[0].Gems, g)
		w.Gems = append(w.Gems, gem{ID: g.ID, Support: true})
	}
	return w, m
}

func TestBreakOnHit(t *testing.T) {
	w, m := breakerBuild(t)
	r := modelResult(t, w, m)
	// Первые два удара по 8 проходят через 500 и 234 брони. На первом действует предел 75%.
	// Девять следующих получают бонус, включая удар после смены состояния.
	const d = 8.0
	first := d * .25
	second := d * 80 / (234 + 80)
	checkValues(t, r, map[string]float64{"FullDPS": (first + second + 9*d*1.25) / 10, "FullPhysicalBonusDPS": 9 * d * .25 / 10,
		"ArmourBreakPerHit": 266, "FirstArmourBreakSeconds": 1.68, "ArmourBreakCount": 1, "FinalEnemyArmour": 0, "ArmourBreakUptimePct": 83.2})
	m.Nodes = []int{15892, 22626}
	r = modelResult(t, w, m)
	// После прибавки в 20% границы 7,128 и 11,88 округляются до 7 и 12.
	checkValues(t, r, map[string]float64{"FullDPS": (first + second + 9*9.5*1.25) / 10, "ArmourBreakSeconds": 30})
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 0, "ArmourBreakCount": 0, "FinalEnemyArmour": 500})
}

func TestBreakProfileAndSupports(t *testing.T) {
	for _, tc := range []struct {
		profile string
		mult    float64
	}{{"rare", 1}, {"magic", 2}, {"normal", 3}} {
		w, m := breakerBuild(t, "DemolisherTwo")
		m.Groups[0].Gems[0].Quality = 20
		m.Config["enemyProfile"] = build.ConfigValue{Value: tc.profile}
		checkValues(t, modelResult(t, w, m), map[string]float64{"ArmourBreakPerHit": 266 * 1.7 * 1.2 * tc.mult, "FirstArmourBreakSeconds": .84})
	}
	w, m := breakerBuild(t)
	m.Nodes = []int{2511, 25300}
	m.Config["critChance"] = build.ConfigValue{Value: "100"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"ArmourBreakPerHit": 266 * 1.45})
}

func TestSunderAndChargeOnBreak(t *testing.T) {
	w, m := breakerBuild(t, "BreakEndurance")
	m.Config["enemyPower"] = build.ConfigValue{Value: "10"}
	g := rotationGem("SkillGemSunder", 10)
	w.Gems = append(w.Gems, gem{ID: g.ID})
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{g}})
	checkValues(t, modelResult(t, w, m), map[string]float64{"ArmourBreakCount": 1, "FirstArmourBreakSeconds": 3.07, "SunderCount": 3, "SunderedUptimePct": 55.4, "EnduranceChargesGained": 1})
	m.Groups[0].Enabled = false
	m.MainGroup = 2
	checkValues(t, modelResult(t, w, m), map[string]float64{"ArmourBreakCount": 0, "SunderCount": 0, "FinalEnemyArmour": 500})
}

func TestBreakRefreshAndExpiry(t *testing.T) {
	a := armourEvents{base: 500, left: 500}
	a.advance(1)
	if a.apply(1, 100, 15) {
		t.Fatal("Частичное разрушение")
	}
	a.advance(14)
	if !a.apply(14, 400, 15) {
		t.Fatal("Нет перехода к полному разрушению")
	}
	a.advance(17)
	if a.apply(17, 100, 15) {
		t.Fatal("Повторная выдача заряда")
	}
	a.advance(31.99)
	if !a.broken {
		t.Fatal("Эффект закончился до срока")
	}
	a.advance(32)
	if a.broken || a.left != 500 {
		t.Fatal("Эффект сохранился на границе")
	}
	r := calculation.Result{Stats: map[string]float64{}}
	a.report(r.Stats, 40)
	checkValues(t, r, map[string]float64{"ArmourBreakCount": 1, "ArmourBreakExpired": 1, "ArmourBreakUptimePct": 45})
}

func TestConsumeOnce(t *testing.T) {
	f := fight{seconds: 10, armour: &armourEvents{base: 500, broken: true, until: 15}}
	g := damageGroup{armour: armourStrike{consume: 40}, damage: native.SkillDamage{Target: native.Target{BrokenArmour: true}, Stats: map[string]float64{"AverageDamage": 100, "PhysicalAverage": 100}}}
	f.now = 2
	f.strikeOnce(&g, 1)
	f.strikeOnce(&g, 1)
	if g.armour.hits != 140+100.0*2/3 || g.armour.bonus != 35 || f.armour.consumed != 1 || f.armour.left != 500 {
		t.Fatal(g.armour.hits, g.armour.bonus, f.armour)
	}
}

func TestManualBreakTimer(t *testing.T) {
	w, m := maceBuild(t)
	m.Config["enemyArmour"] = build.ConfigValue{Value: "500"}
	m.Config["enemyArmourBreakRemaining"] = build.ConfigValue{Value: "2"}
	checkWarning(t, modelResult(t, w, m), "config.enemyArmourBreakRemaining")
	m.Config["enemyArmourBreak"] = build.ConfigValue{Value: "500"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"ArmourBreakUptimePct": 20, "FinalEnemyArmour": 500, "ArmourBreakExpired": 1})
}

func TestArmourSupportComparison(t *testing.T) {
	w, m := breakerBuild(t)
	m.Config["enemyArmour"] = build.ConfigValue{Value: "350"}
	before, err := w.hitDPS(t.Context(), m, compareArmourRotation(m))
	if err != nil || before == nil {
		t.Fatal(err)
	}
	v, err := w.variant(t.Context(), m, before, rotationGem("SupportGemDemolisher", 1).ID, compareArmourRotation(m))
	if err != nil || v.Error != nil || v.Delta == nil || *v.Delta <= 0 {
		t.Fatal("Разрушение на первом ударе должно улучшать DPS ротации", err, v)
	}
}
