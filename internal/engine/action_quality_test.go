package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"testing"
)

func TestNumericSupportOrder(t *testing.T) {
	w, m := maceBuild(t)
	level := build.Gem{ID: "Metadata/Items/Gem/SupportGemHeft", Level: 1, Enabled: true}
	area := rotationGem("SupportGemConcentratedEffect", 1)
	m.Groups[0].Gems = append(m.Groups[0].Gems, level, area)
	expected := map[string]float64{"AverageDamage": (6 + 10*1.3) / 2 * .86 * 1.3 * 1.05, "ManaCost": 25, "AreaIncreasePct": -50}
	checkValues(t, modelResult(t, w, m), expected)
	m.Groups[0].Gems[1], m.Groups[0].Gems[2] = area, level
	checkValues(t, modelResult(t, w, m), expected)
}
func TestDirectQuality(t *testing.T) {
	for _, tc := range []struct {
		id, stat string
		want     float64
	}{
		{"Gem/SkillGemBonestorm", "Speed", 1.1}, {"Gems/SkillGemFrostWall", "CooldownRecovery", 1.2},
	} {
		g := build.Gem{ID: "Metadata/Items/" + tc.id, Level: 10, Quality: 20, Enabled: true}
		r := calculation.Result{Stats: map[string]float64{}}
		applySkillStats(&r, g, "test", false)
		if got := r.Modifiers.Resolve(tc.stat, modifier.Scope{"spell": true}).Apply(1, modifier.Exact); got != tc.want {
			t.Fatal(g.ID, got, r)
		}
	}
}
