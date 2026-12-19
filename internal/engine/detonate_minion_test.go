package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func arsonistExplosionBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := mageBuild(t, "SkeletalArsonist")
	m.Level = 90
	m.Config["minionSpecial"] = build.ConfigValue{Value: "true"}
	m.Config["minionBaseHit"] = build.ConfigValue{Value: "100"}
	m.Config["minionCritChance"] = build.ConfigValue{Value: "0"}
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "0"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2"}
	m.Config["deadMinionLife"] = build.ConfigValue{Value: "1000"}
	m.Config["allyLifePercent"] = build.ConfigValue{Value: "33.3"}
	return w, m
}

func TestArsonistExplosionUsesAbsoluteLifeThreshold(t *testing.T) {
	w, m := arsonistExplosionBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"ArsonistExplosionLifeLimit": 333, "MinionCommands": 1, "Group1CommandHits": 1,
		"MinionCommandMana": 31, "FullMinionDPS": (300 + 80) / 2,
	})
	m.Config["allyLifePercent"] = build.ConfigValue{Value: "33.4"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MinionCommands": 0, "Group1CommandHits": 0, "MinionCommandMana": 0})
}

func TestArsonistExplosionQualityAndLevel(t *testing.T) {
	w, m := arsonistExplosionBuild(t)
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	m.Config["deadMinionLife"] = build.ConfigValue{Value: "2000"}
	m.Config["allyLifePercent"] = build.ConfigValue{Value: "54.8"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"ArsonistExplosionLifeLimit": 1096, "MinionCommands": 1, "Group1CommandHits": 1,
		"MinionCommandMana": 93, "FullMinionDPS": (300 + 240) / 2,
	})
	m.Config["allyLifePercent"] = build.ConfigValue{Value: "0"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MinionCommands": 0, "Group1CommandHits": 0})
}

func TestArsonistSearchAndExplosionHaveSeparateRadii(t *testing.T) {
	w, m := arsonistExplosionBuild(t)
	m.Config["allyLifePercent"] = build.ConfigValue{Value: "20"}
	for _, tc := range []struct {
		search, distance string
		commands, hits   float64
	}{
		{"3", "2.4", 1, 1},
		{"3.01", "2.4", 0, 0},
		{"3", "2.41", 1, 0},
	} {
		m.Config["arsonistSearchDistance"] = build.ConfigValue{Value: tc.search}
		m.Config["arsonistExplosionDistance"] = build.ConfigValue{Value: tc.distance}
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{
			"ArsonistSearchRadiusMetres": 3, "ArsonistExplosionRadiusMetres": 2.4,
			"MinionCommands": tc.commands, "MinionCommandMana": 31 * tc.commands, "Group1CommandHits": tc.hits,
		})
	}
}
