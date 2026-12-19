package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"testing"
)

func TestAmbushingHitPoisonsOnlyOnAmbush(t *testing.T) {
	w, m := perforateModel(t)
	m.Items[0].Raw += "\nAmbushing Hits inflict Poison"
	ordinary := modelResult(t, w, m)
	m.Config["ambushing"] = build.ConfigValue{Value: "true"}
	on := modelResult(t, w, m)
	if ordinary.Stats["PoisonChancePerAttempt"] != 0 || on.Stats["PoisonChancePerAttempt"] != 100 || on.Stats["FullDPS"] <= ordinary.Stats["FullDPS"] {
		t.Errorf("Шанс %v → %v, DPS %v → %v, %v", ordinary.Stats["PoisonChancePerAttempt"], on.Stats["PoisonChancePerAttempt"], ordinary.Stats["FullDPS"], on.Stats["FullDPS"], on.Issues)
	}
}

func TestAmbushingPoisonFromStealth(t *testing.T) {
	w, m, _ := bladeModel(t)
	original := m.Items[0].Raw
	m.Config["inStealth"] = build.ConfigValue{Value: "true"}
	before := modelResult(t, w, m)
	m.Items[0].Raw += "\nAmbushing Hits inflict Poison"
	after := modelResult(t, w, m)
	if after.Stats["FullDPS"] <= before.Stats["FullDPS"] {
		t.Errorf("Из засады %g → %g, %v", before.Stats["FullDPS"], after.Stats["FullDPS"], after.Issues)
	}
	m.Config["inStealth"] = build.ConfigValue{Value: "false"}
	noStealth := modelResult(t, w, m)
	m.Items[0].Raw = original
	plain := modelResult(t, w, m)
	if noStealth.Stats["FullDPS"] != plain.Stats["FullDPS"] || noStealth.Stats["PoisonDPS"] != 0 {
		t.Error("Яд появился при обычном ударе")
	}
}

const periodicLifeLine = "Every 4 seconds, Recover 4 Life for every 0.5 Life Recovery per second from Regeneration"

func TestFourSecondLifeRecovery(t *testing.T) {
	w, m := perforateModel(t)
	m.Config["initialLife"] = build.ConfigValue{Value: "20"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "8"}
	m.Items[0].Raw += "\nRegenerate 1% of maximum Life per second"
	base := modelResult(t, w, m)
	m.Items[0].Raw += "\n" + periodicLifeLine
	after := modelResult(t, w, m)
	if after.Stats["PeriodicLifePulses"] != 2 || after.Stats["PeriodicLifeRecovered"] != 64 || after.Stats["RotationLifeRestored"] <= base.Stats["RotationLifeRestored"] {
		t.Errorf("Регенерация %v. Восстановление %v → %v, %v", after.Stats["LifeRegenPerSecond"], base.Stats["RotationLifeRestored"], after.Stats["RotationLifeRestored"], after.Issues)
	}
}

func TestColdDamageModifierIsGlobal(t *testing.T) {
	w, m := perforateModel(t)
	m.Items[0].Raw += "\nAdds 100 to 100 Cold Damage"
	first := modelResult(t, w, m)
	m.Items[0].Raw += "\n100% increased Cold Damage"
	next := modelResult(t, w, m)
	m.Items[0].Raw = "Vampiric Longsword\nAdds 100 to 100 Cold Damage\n140% increased Cold Damage"
	high := modelResult(t, w, m)
	// Урон Перфорации на уровне 5 равен 64%. Округление до критического множителя.
	checkValues(t, high, map[string]float64{"ColdAverage": 154 * 1.05, "PhysicalAverage": first.Stats["PhysicalAverage"]})
	if first.Stats["ColdAverage"] <= 0 || next.Stats["ColdAverage"] != 2*first.Stats["ColdAverage"] || next.Stats["PhysicalAverage"] != first.Stats["PhysicalAverage"] {
		t.Errorf("Средний холод %v → %v, %v", first.Stats["ColdAverage"], next.Stats["ColdAverage"], next.Issues)
	}
}

func TestPeriodicLifePulseBoundaries(t *testing.T) {
	for _, tc := range []struct{ at, rate, space, want float64 }{
		{3.999, 1, 100, 0}, {4, .499, 100, 0}, {4, .5, 100, 4}, {4, .999, 100, 4}, {4, 1, 100, 8}, {4, 1, 3, 3}, {4, 2, 0, 0},
	} {
		f := fight{life: poolBudget{cap: 100, current: 100 - tc.space, regen: tc.rate}}
		f.passive.stats = map[string]float64{}
		f.passive.nextRegenPulse = 4
		f.regenPulse(tc.at)
		f.regenPulse(tc.at)
		if f.life.recovered != tc.want {
			t.Errorf("Момент %v, регенерация %v. Получено %v вместо %v", tc.at, tc.rate, f.life.recovered, tc.want)
		}
	}
}
