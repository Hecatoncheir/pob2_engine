package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"math"
	"testing"
)

func TestScenarioIndependentWindows(t *testing.T) {
	var g damageGroup
	g.damage.Stats = map[string]float64{"HitDPS": 10, "HitChance": 80, "CritChance": 25}
	var e recentEvents
	for _, age := range []float64{8, 4, 0} {
		e.strike(&g, age)
	}
	g.minion = true
	e.strike(&g, 0)
	if e.hit != 0.8 || math.Abs(e.crit-0.36) > 1e-8 {
		t.Fatal(e)
	}
}
func TestScenarioOverride(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"battleScenario": {Value: "boss"}, "moving": {Value: "true"}, "enemyProfile": {Value: "rare"}}}
	r := calculation.Result{}
	copy := scenarioModel(m, &r)
	if copy.Config["rotationSeconds"].Value != "30" || copy.Config["moving"].Value != "true" || copy.Config["enemyProfile"].Value != "rare" || len(m.Config) != 3 {
		t.Fatal(copy.Config)
	}
	missing(&r, "critLastEight", "")
	missing(&r, "enduranceSpent", "")
	r.Stats = map[string]float64{"RecentCriticalProbability": 0.2, "RotationSeconds": 30, "EnduranceChargesSpent": 1, "EnduranceChargesLastSpent": 22}
	if len(eventOverrides(copy, r)) != 2 || copy.Config["critLastEight"].Value != "false" || copy.Config["enduranceSpent"].Value != "false" {
		t.Fatal(copy.Config)
	}
}
func TestScenarioIntegration(t *testing.T) {
	w, m := rotationModel(t)
	for _, choice := range scenarioChoices {
		id := choice["value"].(string)
		m.Config = map[string]build.ConfigValue{"battleScenario": {Type: "string", Value: id}}
		r := modelResult(t, w, m)
		if r.Stats["FullDPS"] <= 0 || len(m.Config) != 1 {
			t.Fatal(id, r.Issues)
		}
		if id == "boss" && r.Stats["RotationSeconds"] != 30 {
			t.Fatal(id)
		}
		for _, issue := range r.Issues {
			if issue.Code == "unsupported" && issue.Path == "config.battleScenario" {
				t.Fatal(issue)
			}
		}
	}
}
