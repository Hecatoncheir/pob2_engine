package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestMountedChargeGloryReadiness(t *testing.T) {
	w, m := rotationModel(t)
	g := build.Gem{ID: "Metadata/Items/Gem/SkillGemMountedCharge", Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: g.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{g}}}
	m.Config = map[string]build.ConfigValue{"initialGlory": {Value: "99"}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MountedGloryRequired": 100, "MountedInitialGlory": 99, "MountedGloryReady": 0})
	m.Config["initialGlory"] = build.ConfigValue{Value: "100"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MountedGloryRequired": 100, "MountedInitialGlory": 100, "MountedGloryReady": 1})
}
