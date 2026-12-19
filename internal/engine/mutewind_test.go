package engine

import (
	"strings"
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
	unsupported := false
	for _, issue := range r.Issues {
		unsupported = unsupported || issue.Code == "unsupported" && strings.Contains(issue.Path, g.ID)
	}
	if !unsupported {
		t.Fatal("Ограничение расчёта связанных действий должно сохраняться")
	}
	m.Groups[0].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MutewindQualityColdPct": 10, "MutewindMaxSlamsNoOtherHits": 5})
	if r.Stats["FullDPS"] > 0 {
		t.Fatal("Параметры бури не должны создавать попадания без модели событий")
	}
}
