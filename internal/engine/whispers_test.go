package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"testing"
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
