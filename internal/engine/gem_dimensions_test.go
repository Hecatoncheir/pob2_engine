package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
	"testing"
)

func TestAreaDimensions(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"BaseSkillRadius": 20, "BaseSecondaryRadius": 10, "QualityRadius": 2, "GemEffectSeconds": 2}}
	r.Modifiers.Add("SkillArea", modifier.Increase, 44, "test")
	r.Modifiers.Add("SkillDuration", modifier.More, -40, "test")
	resolveDimensions(&r)
	for k, want := range map[string]float64{"SkillRadius": 26.4, "SecondaryRadius": 12, "SkillEffectSeconds": 1.2} {
		if math.Abs(r.Stats[k]-want) > 1e-8 {
			t.Errorf("%s = %v", k, r.Stats[k])
		}
	}
}
func TestOrbOverabundance(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"BaseDuration": 12}}
	g := build.Gem{ID: "Metadata/Items/Gems/SupportGemOverabundance", Level: 1}
	if applyLimitSupport(&r, stormID, g, "test") || !applyLimitSupport(&r, orbID, g, "test") {
		t.Fatal("неверное условие поддержки")
	}
	applyTiming(&r)
	if r.Stats["Duration"] != 6 || r.Modifiers.Resolve("OrbLimit", nil).Base != 1 {
		t.Fatal(r.Stats)
	}
}

func TestBloodstalkerFixedRadius(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	g := build.Gem{ID: "Metadata/Items/Gems/SkillGemAscendancyBloodstalker", Level: 10}
	gemDimensions(&r, g)
	r.Modifiers.Add("SkillArea", modifier.Increase, 44, "test")
	resolveDimensions(&r)
	checkValues(t, r, map[string]float64{"SkillRadius": 120, "UnscalableRadius": 50})
}
