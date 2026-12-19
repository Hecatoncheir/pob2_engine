package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestExpressionUsesItsOwnCooldownRecovery(t *testing.T) {
	m := build.Model{Groups: []build.Group{{Enabled: true, Gems: []build.Gem{{
		ID: expressionGem, Enabled: true, Level: 10, Quality: 20,
	}}}}}
	for _, tc := range []struct {
		quality int
		ready   float64
	}{{20, .25 / 1.3}, {0, .25 / 1.1}} {
		m.Groups[0].Gems[0].Quality = tc.quality
		r := calculation.Result{Stats: map[string]float64{"ElementalExpression": 1, "Str": 10}}
		r.Modifiers.Add("CooldownRecovery", modifier.Increase, 10, "tree")
		r.Modifiers.Add("CooldownRecovery", modifier.Increase, 200, "gem.2.support")
		e := expressionState{}
		e.setup(m, &r)
		g := damageGroup{id: "Metadata/Items/Gem/SkillGemGuillotineDrop", damage: native.SkillDamage{Stats: map[string]float64{
			"WeaponPhysicalMin": 100, "WeaponPhysicalMax": 100, "HitChance": 100, "CritChance": 100,
		}}}
		e.trigger(0, &g)
		e.trigger(tc.ready-.001, &g)
		if e.casts != 1 {
			t.Fatalf("Качество %d, до готовности %g с: срабатываний %g", tc.quality, tc.ready, e.casts)
		}
		e.trigger(tc.ready, &g)
		if e.casts != 2 || math.Abs(g.expressionDamage-364) > 1e-8 {
			t.Fatalf("Качество %d, в момент готовности %g с: срабатываний %g, урон %g", tc.quality, tc.ready, e.casts, g.expressionDamage)
		}
	}
}
