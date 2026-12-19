package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestMutewindDurabilityAndQuality(t *testing.T) {
	w, m := perforateModel(t)
	g := build.Gem{ID: "Metadata/Items/Gems/SkillGemTempestOfTheMutewind", Level: 10, Enabled: true}
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MutewindDurability": 10, "MutewindSlamHitCost": 2, "MutewindMaxSlamsNoOtherHits": 5, "MutewindSlamDelaySeconds": .3, "MutewindQualityColdPct": 0})
	for _, issue := range r.Issues {
		if issue.Code == "unsupported" || issue.Path == "config.objectProjectileGroup" {
			t.Fatal("Без снарядов не нужен внешний источник", issue)
		}
	}
	m.Groups[0].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MutewindQualityColdPct": 10, "MutewindMaxSlamsNoOtherHits": 5})
	if r.Stats["FullDPS"] > 0 {
		t.Fatal("Параметры бури не должны создавать попадания без модели событий")
	}
}
