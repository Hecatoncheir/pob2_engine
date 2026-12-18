package engine

import (
	"math"
	"testing"
)

func TestWardBuffRecharge(t *testing.T) {
	s := map[string]float64{"EstimatedHitTaken": 150, "EstimatedFireHitTaken": 100, "SorceryWardMaximum": 200, "SorceryWardDelay": 7.1}
	p := defenceSeries{sorcery: 200}
	for _, tc := range []struct{ at, hit float64 }{{1, 50}, {3, 50}, {10, 150}, {10.1, 50}} {
		p.at = tc.at
		if got := p.absorbSpellWard(150, s); got != tc.hit {
			t.Fatalf("При t=%g получено %g вместо %g", tc.at, got, tc.hit)
		}
	}
	s["EstimatedFireHitTaken"] = 0
	if p.absorbSpellWard(150, s) != 150 || p.sorcery != 100 || s["SorceryWardRecharges"] != 1 {
		t.Fatal("Физический удар изменил щит от чар")
	}
}

func TestWardBuffDepletion(t *testing.T) {
	s := map[string]float64{"LeylineContact": 10, "LeylineWardLoss": 36.15, "LeylineDamagePct": 19, "LeylineRespawn": 8}
	f := fight{seconds: 10}
	f.chainState.ward, f.chainState.capacity, f.chainState.regen = 114, 114, 5.7
	f.gems.stats = s
	f.setupLeylines(s)
	end := f.gems.lines.boundary(&f, 10)
	if math.Abs(end-114/(36.15-5.7)) > 1e-8 || f.leylineFactor(&damageGroup{}) != 1.19 {
		t.Fatal(end)
	}
	f.leylineTick(0, end)
	f.now = end
	if f.leylineFactor(&damageGroup{}) != 1 || math.Abs(s["LeylineWardSpent"]-36.15*end) > 1e-8 {
		t.Fatal(s)
	}
}

func TestWardBuffCharges(t *testing.T) {
	run := func(seconds string) float64 {
		r := ritualModel(t, "PowerLeylines", "", map[string]string{"leylineContactSeconds": seconds}, "Fireball")
		return r.Stats["PowerChargesGained"]
	}
	if run("0.89") != 0 || run("0.9") != 1 || run("10") != 2 {
		t.Fatal("Порог контакта или повторное появление силовой линии")
	}
}

func TestWardBuffScales(t *testing.T) {
	r := ritualModel(t, "SirensScales", "", map[string]string{"coldHit": "100", "physicalHit": "100", "fireHit": "100"}, "Fireball")
	checkValues(t, r, map[string]float64{"EstimatedColdHitTaken": 71, "EstimatedPhysicalHitTaken": 71, "EstimatedFireHitTaken": 100, "ScalesManaDrain": 476.0 / 60})
}

func TestSacrificeResources(t *testing.T) {
	r := ritualModel(t, "BloodRage", "", map[string]string{"currentRage": "25"})
	checkValues(t, r, map[string]float64{"BloodRageConsumed": 25, "FrenzyChargesGained": 1, "Group1Uses": 1})
	r = ritualModel(t, "FeastOfFlesh", "", map[string]string{"nearbyCorpses": "6", "initialLife": "500", "initialMana": "0"}, "Fireball")
	checkValues(t, r, map[string]float64{"FeastCorpses": 6, "FeastLifeRestored": 540, "Group1Uses": 2})
	r = ritualModel(t, "BloodSacrifice", "", nil, "Fireball")
	if r.Stats["MaliceLifeLoss"] <= 0 || r.Stats["RotationLifeSpent"] <= 0 {
		t.Fatal("Не потрачены жизнь или осквернённая кровь")
	}
}

func TestWardRemnantOverflow(t *testing.T) {
	f := fight{seconds: 12}
	s := map[string]float64{"WardRemnantGain": 56, "WardRemnantOnKillPct": 25, "WardRemnantOnImmobilisePct": 50, "WardRemnantCooldown": 3, "WardRemnantDuration": 8, "WardOverflowPct": 50, "MaxRunicWard": 114}
	f.gems.stats = s
	f.gems.setupWardDrops(s)
	f.chainState.capacity, f.chainState.ward, f.chainState.regen = 114, 114, 5.7
	for range 4 {
		f.createWardDrop(true)
	}
	if f.chainState.ward != 170 {
		t.Fatal(f.chainState.ward)
	}
	for range 4 {
		f.createWardDrop(false)
	}
	f.now = 2
	if *f.chainState.pool(&f) != 171 || s["WardRemnantsCreated"] != 2 {
		t.Fatal("Не сохранено переполнение или обойдена перезарядка", s)
	}
	if !f.spendSequenceWard(100) || f.chainState.ward != 71 {
		t.Fatal("Не расходуется переполнение")
	}
	f.now = 12
	if *f.chainState.pool(&f) != 114 {
		t.Fatal("Обычное восстановление превысило максимум")
	}
}
