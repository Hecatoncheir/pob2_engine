package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestEviscerateRequiresAndConsumesFrenzy(t *testing.T) {
	w, m := perforateModel(t)
	g := build.Gem{ID: "Metadata/Items/Gems/SkillGemEviscerate", Level: 10, Enabled: true}
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "3"}, "hitChance": {Value: "100"}, "enemyArmour": {Value: "0"}}
	for _, tc := range []struct {
		charges              string
		uses, strikes, spent float64
	}{{"0", 0, 0, 0}, {"1", 1, 3, 1}, {"3", 1, 9, 3}} {
		m.Config["frenzyCharges"] = build.ConfigValue{Value: tc.charges}
		r := modelResult(t, w, m)
		if r.Stats["Group1Uses"] != tc.uses || r.Stats["Group1Strikes"] != tc.strikes || r.Stats["FrenzyChargesSpent"] != tc.spent {
			t.Errorf("Заряды %s: применения %v, удары %v, расход %v", tc.charges, r.Stats["Group1Uses"], r.Stats["Group1Strikes"], r.Stats["FrenzyChargesSpent"])
		}
		if tc.charges == "0" && r.Stats["RotationManaSpent"] != 0 {
			t.Fatal("Без заряда умение не должно расходовать ману", r.Stats["RotationManaSpent"])
		}
	}
}

func TestEviscerateStopsAtFightEnd(t *testing.T) {
	w, m := perforateModel(t)
	g := build.Gem{ID: eviscerateID, Level: 10, Quality: 20, Enabled: true}
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "1"}, "hitChance": {Value: "100"}, "frenzyCharges": {Value: "3"}}
	r := modelResult(t, w, m)
	if r.Stats["Group1Strikes"] != 10 || r.Stats["FrenzyChargesSpent"] != 3 {
		t.Fatal("Удары после конца боя не учитываются, заряды расходуются в начале", r.Stats["Group1Strikes"], r.Stats["FrenzyChargesSpent"])
	}
}

func TestEviscerateDamageAndQuality(t *testing.T) {
	w, m := perforateModel(t)
	g := build.Gem{ID: eviscerateID, Level: 10, Enabled: true}
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "3"}, "hitChance": {Value: "100"}, "enemyArmour": {Value: "0"}, "frenzyCharges": {Value: "1"}}
	r := modelResult(t, w, m)
	if r.Stats["EviscerateBaseZoneMetres"] != 6 || r.Stats["EviscerateZoneGrowthPerKillPct"] != 10 || r.Stats["EviscerateZoneGrowthLimitPct"] != 100 {
		t.Fatal("Параметры зоны должны браться из клиента", r.Stats["EviscerateBaseZoneMetres"], r.Stats["EviscerateZoneGrowthPerKillPct"], r.Stats["EviscerateZoneGrowthLimitPct"])
	}
	want := r.Stats["AverageDamage"] * 3.15 / 3
	if math.Abs(r.Stats["FullHitDPS"]-want) > 1e-8 {
		t.Fatal("Каждый удар должен усиливаться за предыдущие", r.Stats["FullHitDPS"], want)
	}
	first := 1 / r.Stats["Speed"] / 5.8
	if math.Abs(r.Stats["Group1FirstHitSeconds"]-first) > 1e-8 {
		t.Fatal("Скорость серии должна применяться с первого удара", r.Stats["Group1FirstHitSeconds"], first)
	}
	m.Groups[0].Gems[0].Quality = 20
	quality := modelResult(t, w, m)
	if quality.Stats["Group1Strikes"] != 4 {
		t.Fatal("Качество 20 добавляет удар на заряд", quality.Stats["Group1Strikes"])
	}
	m.Groups[0].Gems[0].Quality = 0
	m.Config["frenzyCharges"] = build.ConfigValue{Value: "3"}
	three := modelResult(t, w, m)
	want = three.Stats["AverageDamage"] * 10.8 / 3
	if math.Abs(three.Stats["FullHitDPS"]-want) > 1e-8 {
		t.Fatal("При трёх зарядах учитываются девять последовательно усиленных ударов", three.Stats["FullHitDPS"], want)
	}
}

func TestEviscerateWaitsForFrenzy(t *testing.T) {
	w, m := perforateModel(t)
	g := build.Gem{ID: eviscerateID, Level: 10, Enabled: true}
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "2"}, "hitChance": {Value: "100"}, "frenzyCharges": {Value: "0"}, "frenzyChargeRate": {Value: "1"}}
	r := modelResult(t, w, m)
	want := 1 + 1/r.Stats["Speed"]/5.8
	if r.Stats["Group1Uses"] != 1 || r.Stats["Group1Strikes"] != 3 || math.Abs(r.Stats["Group1FirstHitSeconds"]-want) > 1e-8 {
		t.Fatal("Серия должна начаться после получения заряда", r.Stats["Group1Uses"], r.Stats["Group1Strikes"], r.Stats["Group1FirstHitSeconds"], want)
	}
}

func TestEviscerateCannotGainFrenzyDuringSeries(t *testing.T) {
	w, m := perforateModel(t)
	g := build.Gem{ID: eviscerateID, Level: 10, Enabled: true}
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "1"}, "hitChance": {Value: "100"}, "frenzyCharges": {Value: "1"}, "frenzyChargeRate": {Value: "10"}}
	r := modelResult(t, w, m)
	if r.Stats["FrenzyChargesGained"] != 3 {
		t.Fatal("Заряды, появившиеся во время серии, не должны начисляться", r.Stats["FrenzyChargesGained"], r.Stats["Group1Uses"], r.Stats["Group1Strikes"])
	}
}

func TestEviscerateDoesNotUseUnrelatedKills(t *testing.T) {
	w, m := perforateModel(t)
	g := build.Gem{ID: eviscerateID, Level: 10, Enabled: true}
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "3"}, "hitChance": {Value: "100"}, "frenzyCharges": {Value: "1"}, "baseKills": {Value: "3"}, "nearbyEnemies": {Value: "0"}}
	r := modelResult(t, w, m)
	if r.Stats["Group1Strikes"] != 3 {
		t.Fatal("Посторонние убийства без следующей цели не продлевают серию", r.Stats["Group1Strikes"])
	}
}

func TestFlickerPackKills(t *testing.T) {
	w, m := perforateModel(t)
	w.Gems = []gem{{ID: eviscerateID}}
	m.Groups[0].Gems = []build.Gem{{ID: eviscerateID, Level: 10, Enabled: true}}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "6"}, "enemyLevel": {Value: "10"}, "hitChance": {Value: "100"}, "enemyFinalLife": {Value: "1"}, "frenzyCharges": {Value: "1"}, "enemyProfile": {Value: "magic"}, "nearbyEnemies": {Value: "4"}, "flickerTargetDistance": {Value: "6.6"}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Strikes": 5, "EviscerateKills": 5, "EviscerateExtraStrikes": 8, "EvisceratePeakRadiusMetres": 9, "FrenzyChargesSpent": 1})
	m.Config["flickerTargetDistance"] = build.ConfigValue{Value: "6.61"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Strikes": 1, "EviscerateKills": 1})
}

func TestFlickerPackCapAndNoSpill(t *testing.T) {
	v := flickerPack{base: 6, growth: 10, limit: 100, bonus: 3, targets: 14, life: 100, remaining: 100}
	s := map[string]float64{}
	for range 12 {
		v.hit(2000, s)
	}
	if v.targets != 2 || v.remaining != 100 || v.radius != 12 || v.extra != 36 {
		t.Fatal(v)
	}
}
