package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestRotationEvents(t *testing.T) {
	var ref struct {
		Client, Tree, Formula string
		Cases                 []struct {
			Name, Element string
			Low, High     float64
			Config        map[string]string
			Expected      map[string]float64
		}
	}
	raw, err := os.ReadFile("../../testdata/native/rotation_events.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	if v := LeagueVersion(); v.Client != ref.Client || v.Tree != ref.Tree || formulaVersion != ref.Formula {
		t.Fatal(v)
	}
	for _, sample := range ref.Cases {
		t.Run(sample.Name, func(t *testing.T) {
			w, m := supportModel(t)
			skill := rotationGem("SkillGem"+sample.Name, 10)
			w.Gems = append(w.Gems, gem{ID: skill.ID, Damage: map[int][]any{10: {sample.Element, sample.Low, sample.High}}})
			m.Groups[0].Gems = []build.Gem{skill}
			m.Config = map[string]build.ConfigValue{}
			for k, v := range sample.Config {
				m.Config[k] = build.ConfigValue{Value: v}
			}
			checkValues(t, modelResult(t, w, m), sample.Expected)
		})
	}
}

func TestTriggeredBombStillWaitsForExplosion(t *testing.T) {
	w, m := rotationModel(t)
	group := triggerGroup("CastOnBlock")
	group.Gems[1] = rotationGem("SkillGemFrostBomb", 10)
	m.Groups[0] = group
	m.Config = map[string]build.ConfigValue{"triggerEnergyRate": {Value: "100"}, "campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "4"}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"TriggeredCasts": 1, "Group1PulseHits": 0, "FullDPS": 0})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "6"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"TriggeredCasts": 1, "Group1PulseHits": 1})
}
