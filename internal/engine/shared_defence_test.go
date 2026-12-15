package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"testing"
)

func TestSharedResources(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"incomingInterval": {Value: "1"}}}
	s := map[string]float64{"LifeUnreserved": 101, "ManaUnreserved": 100, "EnergyShield": 10, "ManaBeforeLifePct": 50, "EstimatedHitTaken": 50, "ManaRegenPerSecond": 5}
	r := calculation.Result{Stats: s}
	f := budget(m, s)
	f.startDefence(m, &r)
	f.mana.spend(90)
	f.until(1)
	if f.mana.current != 0 || f.life.current != 75 {
		t.Fatal(f.mana.current, f.life.current)
	}
	f.until(1.5)
	if f.mana.current != 2.5 {
		t.Fatal(f.mana.current)
	}
}
func TestLethalInterrupt(t *testing.T) {
	w, m := perforateModel(t)
	m.Config["physicalHit"] = build.ConfigValue{Value: "100000"}
	m.Config["incomingInterval"] = build.ConfigValue{Value: "0.1"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"DefenceHits": 1, "DefenceDeathSeconds": .1, "RotationLifeRemaining": 0, "FullDPS": 0})
}

func TestFrozenAttacker(t *testing.T) {
	for _, single := range []bool{false, true} {
		m := build.Model{Config: map[string]build.ConfigValue{"incomingInterval": {Value: "1"}, "rotationSeconds": {Value: "10"}}}
		if single {
			m.Config["singleAttacker"] = build.ConfigValue{Value: "true"}
		}
		s := map[string]float64{"LifeUnreserved": 101, "EstimatedHitTaken": 1, "MaximumRage": 30, "InitialRage": 23, "RageWhenHit": 3}
		f := budget(m, s)
		f.startDefence(m, &calculation.Result{Stats: s})
		f.frost.until = 3
		f.until(4)
		hits, uptime, rage := 4., 30., 7.
		if single {
			hits, uptime, rage = 2, 10, 6
		}
		if s["DefenceHits"] != hits || s["FrozenAttacksPrevented"] != 4-hits || s["HitRecentlyUptimePct"] != uptime || s["RageFromIncomingHits"] != rage {
			t.Fatal(s)
		}
	}
}
