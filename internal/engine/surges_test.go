package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestSurgeUsesRadiusAndModifiersOfItsOwnSkill(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	for _, el := range []string{"Cold", "Fire", "Lightning"} {
		r.Modifiers.Add(el+"SurgePerCharge", modifier.Base, 1, "tree.7979")
	}
	r.Modifiers.Add("SkillArea", modifier.Increase, 100, "gem.1.2.support")
	m := build.Model{Groups: []build.Group{{Enabled: true, Gems: []build.Gem{{
		ID: surgeGem, Enabled: true, Level: 20, Quality: 20,
	}}}}, Config: map[string]build.ConfigValue{"surgeHits": {Value: "1"}}}
	var s surgeState
	s.setup(m, &r)
	checkValues(t, r, map[string]float64{"SurgeRadiusMetres": 2.1, "SurgeAttackDamagePct": 217})
	g := damageGroup{damage: native.SkillDamage{Stats: map[string]float64{
		"WeaponPhysicalMin": 100, "WeaponPhysicalMax": 100, "HitChance": 100,
	}}}
	g.damage.Mods.Add("Damage", modifier.More, 100, "gem.1.2.support")
	g.damage.Mods.Add("Damage", modifier.Increase, 10, "tree")
	s.blast(&g)
	if math.Abs(g.surgeDamage-716.1) > 1e-8 {
		t.Errorf("Три взрыва по 217 × 1,1 должны дать 716,1, получено %g", g.surgeDamage)
	}
}
