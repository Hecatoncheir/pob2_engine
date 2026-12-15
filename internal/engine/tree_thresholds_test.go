package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestPlayerFreezeThreshold(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"Life": 501, "EnergyShield": 301}}
	r.Modifiers.Add("ShieldToFreeze", modifier.Base, 50, "tree.4031")
	r.Modifiers.Add("ElementalAilmentThreshold", modifier.Increase, 20, "tree")
	r.Modifiers.Add("FreezeThreshold", modifier.Increase, 10, "tree")
	shieldThresholds(&r)
	if r.Stats["AilmentThreshold"] != 250 || r.Stats["PlayerFreezeThreshold"] != 521 {
		t.Fatal(r.Stats)
	}
}

func TestIncreasedCullNeedsCullingStrike(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	r.Modifiers.Add("CullThreshold", modifier.Increase, 5, "tree.20467")
	m := build.Model{Config: map[string]build.ConfigValue{"enemyRare": {Value: "true"}, "enemyLifePct": {Value: "10.5"}}}
	encounterEvents(m, &r)
	if r.Stats["CullThresholdPct"] != 0 || effectiveCullThreshold(&r, 10, 20) != 12.5 {
		t.Fatal(r.Stats)
	}
	r.Modifiers.Add("CullingStrike", modifier.Base, 1, "tree")
	encounterEvents(m, &r)
	if r.Stats["CullThresholdPct"] != 10.5 || r.Stats["CullOnNextHit"] != 1 {
		t.Fatal(r.Stats)
	}
}

func TestElementalSpeedAndSkillTags(t *testing.T) {
	for _, tc := range []struct {
		id            string
		speed, damage float64
	}{
		{"AscendancyElementalExpression", 8, 0}, {"BearFuryOfTheMountain", 8, 10}, {"HeraldOfBlood", 0, 15},
	} {
		r := calculation.Result{Stats: map[string]float64{}}
		r.Modifiers.Add("ElementalSpeed", modifier.Increase, 8, "tree")
		r.Modifiers.Add("HeraldDamage", modifier.Increase, 15, "tree")
		r.Modifiers.Add("FissureDamage", modifier.Increase, 10, "tree")
		applySkillScope(&r, build.Gem{ID: "Metadata/Items/Gem/SkillGem" + tc.id})
		if r.Modifiers.Resolve("Speed", modifier.Scope{"attack": true}).Increased != tc.speed || r.Modifiers.Resolve("Damage", nil).Increased != tc.damage {
			t.Fatal(tc.id, r.Modifiers)
		}
	}
}
