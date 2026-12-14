package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestDefenceWindow(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"incomingInterval": {Value: "2"}, "rotationSeconds": {Value: "4"}}}
	r := calculation.Result{Stats: map[string]float64{"LifeUnreserved": 100, "EnergyShield": 50, "ManaUnreserved": 20, "EnergyShieldRechargePerSecond": 10, "EnergyShieldRechargeDelay": 1, "ManaBeforeLifePct": 50, "EstimatedHitTaken": 80}}
	defenceWindow(m, &r)
	checkValues(t, r, map[string]float64{"DefenceHits": 2, "DefenceManaLeft": 0, "DefenceShieldLeft": 0, "DefenceLifeLeft": 20})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "10"}
	defenceWindow(m, &r)
	checkValues(t, r, map[string]float64{"DefenceHits": 3, "DefenceDeathSeconds": 6, "DefenceLifeLeft": 0})
}

func TestIndependentCooldowns(t *testing.T) {
	group := func(cooldown float64) *damageGroup {
		return &damageGroup{damage: native.SkillDamage{Stats: map[string]float64{"Speed": 2, "Cooldown": cooldown, "HitChance": 100}}}
	}
	for _, enabled := range []bool{false, true} {
		f := fight{seconds: 4, independent: enabled}
		groups := []*damageGroup{group(2), group(0)}
		f.run(groups, nil, cycle(groups))
		want := 2.
		if enabled {
			want = 6
		}
		if groups[0].uses != 2 || groups[1].uses != want {
			t.Fatal(enabled, groups[0].uses, groups[1].uses)
		}
	}
}
