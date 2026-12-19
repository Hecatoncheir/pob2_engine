package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestMinionSplashExcludesMainTarget(t *testing.T) {
	w, m := rotationModel(t)
	a := rotationGem("SkillGemSkeletalReaver", 10)
	m.Groups[0].Gems = []build.Gem{a}
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "minionCount": {Value: "2"}}
	base := modelResult(t, w, m)
	if base.Stats["FullDPS"] <= 0 || base.Stats["MinionAverageDamage"] <= 0 {
		t.Fatal("Нужен бьющий приспешник")
	}
	for _, tc := range []struct {
		rank string
		area float64
	}{{"", 1}, {"Two", 1.2}} {
		support := rotationGem("SupportGemMinionMeleeSplash"+tc.rank, 1)
		w.Gems = append(w.Gems, gem{ID: support.ID, Support: true})
		m.Groups[0].Gems = []build.Gem{a, support}
		result := modelResult(t, w, m)
		checkValues(t, result, map[string]float64{"FullDPS": base.Stats["FullDPS"], "MinionSplashRadiusMetres": 1.5 * math.Sqrt(tc.area), "MinionSplashHitBeforeDefence": base.Stats["MinionAverageDamage"]})
		m.Groups[0].Gems[1].Enabled = false
		if modelResult(t, w, m).Stats["MinionSplashRadiusMetres"] != 0 {
			t.Fatal("Выключенная поддержка создала удар по площади")
		}
	}
}
