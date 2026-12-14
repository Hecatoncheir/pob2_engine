package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"testing"
)

func TestPeriodicHits(t *testing.T) {
	for _, test := range []struct {
		gem, element, seconds, contact string
		hits, uses, mana               float64
	}{
		{"SkillGemBallLightning", "lightning", "10", "1", 46, 10, 330},
		{"SkillGemBallLightning", "lightning", "2", "0.2", 2, 2, 66},
		{"SkillGemBallLightning", "lightning", "2", "0", 0, 2, 66},
		{"SkillGemFirestorm", "fire", "10", "1", 41, 7, 400},
		{"SkillGemFirestorm", "fire", "1.8", "1", 0, 1, 100},
	} {
		w, m := supportModel(t)
		active := rotationGem(test.gem, 10)
		m.Groups[0].Gems = []build.Gem{active}
		w.Gems = append(w.Gems, gem{ID: active.ID, Damage: map[int][]any{10: {test.element, 10., 30.}}})
		m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: test.seconds}, "projectileContactSeconds": {Value: test.contact}}
		checkValues(t, modelResult(t, w, m), map[string]float64{"Group1PulseInterval": .2, "Group1PulseHits": test.hits, "Group1Uses": test.uses, "RotationManaSpent": test.mana})
	}
}
