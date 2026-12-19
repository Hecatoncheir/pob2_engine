package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestWhispersSingleAndPack(t *testing.T) {
	w, m := perforateModel(t)
	const id = "Metadata/Items/Gems/SkillGemWhispersOfTheDamned"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups = append([]build.Group{boltGroup(id)}, m.Groups...)
	m.MainGroup = 1
	m.Groups[0].Gems[0].Level = 10
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "6"}
	m.Config["warcryPower"] = build.ConfigValue{Value: "50"}
	single := modelResult(t, w, m)
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "6"}
	multi := modelResult(t, w, m)
	checkValues(t, multi, map[string]float64{"WhispersSharePct": 12.5, "WhispersGranted": 5})
	if multi.Stats["WhispersLifeLostTotal"] <= 0 || multi.Stats["WhispersEmpowered"] <= 0 || single.Stats["WhispersLifeLostTotal"] != 0 {
		t.Fatal(multi.Stats["WhispersEmpowered"], multi.Stats["WhispersLifeLostTotal"], multi.Stats["Group2Uses"], multi.Issues)
	}
}

func TestWhispersIntervals(t *testing.T) {
	w := newWhisperSeries(build.Model{}, nil, 10, 2)
	// Урон действует с 0 до 6 с и с 8 до 10 с. Два наложения пересекаются.
	// Связь есть с 1 до 4 и с 5 до 9 с, то есть 5 секунд из 8.
	w.link(1, 4, .2)
	w.link(5, 9, .2)
	w.effect([]float64{0, 2, 8}, 4, 16, 8)
	w.events = append(w.events, whisperEvent{at: 4, hit: 50, chaos: 50}, whisperEvent{at: 5, hit: 15, chaos: 10})
	s := map[string]float64{}
	w.finish(nil, s)
	if s["WhispersDotLifeLostPerOtherTarget"] != 10 || s["WhispersHitLifeLostPerOtherTarget"] != 2 || s["WhispersLifeLostTotal"] != 24 {
		t.Fatal(s)
	}
}

func TestWhispersDeaths(t *testing.T) {
	for _, tc := range []struct {
		life, linked, total, primaryDeath, linkedDeath float64
	}{
		{35, 100, 6, 3, 0}, {1000, 3, 6, 0, 3}, {35, 3, 6, 3, 3},
	} {
		w := &whisperSeries{seconds: 10, others: 2, primary: tc.life, linked: tc.linked}
		w.link(1, 9, .2)
		w.effect([]float64{0}, 10, 10, 5)
		w.events = append(w.events, whisperEvent{at: 2, hit: 5, chaos: 5}, whisperEvent{at: 4, hit: 5, chaos: 5})
		s := map[string]float64{}
		w.finish(nil, s)
		if s["WhispersLifeLostTotal"] != tc.total || s["WhispersPrimaryDeathSeconds"] != tc.primaryDeath || s["WhispersLinkedDeathSeconds"] != tc.linkedDeath {
			t.Fatal(tc, s)
		}
	}
}

func TestWhispersLethalHitDoesNotRecur(t *testing.T) {
	w := &whisperSeries{seconds: 10, others: 3, primary: 10, linked: 50}
	w.link(0, 8, .2)
	w.events = append(w.events, whisperEvent{at: 1, hit: 10, chaos: 10}, whisperEvent{at: 1, hit: 10, chaos: 10})
	s := map[string]float64{}
	w.finish(nil, s)
	if s["WhispersLifeLostTotal"] != 6 || s["WhispersPrimaryDeathSeconds"] != 1 {
		t.Fatal(s)
	}
}
