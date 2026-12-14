package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestSeriesExamples(t *testing.T) {
	var ref struct {
		Client, Tree, Formula, Weapon string
		Level                         int
		Conditions                    map[string]string
		Cases                         []struct {
			Name     string
			Settings map[string]string
			Expected map[string]float64
		}
	}
	raw, err := os.ReadFile("../../testdata/native/series.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	v := LeagueVersion()
	if v.Client != ref.Client || v.Tree != ref.Tree || formulaVersion != ref.Formula {
		t.Fatal(v)
	}
	for _, sample := range ref.Cases {
		t.Run(sample.Name, func(t *testing.T) {
			w, m := maceBuild(t)
			m.Level = 90
			for k, x := range ref.Conditions {
				m.Config[k] = build.ConfigValue{Value: x}
			}
			for k, x := range sample.Settings {
				m.Config[k] = build.ConfigValue{Value: x}
			}
			g := rotationGem("SkillGem"+sample.Name, ref.Level)
			w.Gems = []gem{{ID: g.ID}}
			m.Items[0].Raw = ref.Weapon
			m.Groups[0].Gems = []build.Gem{g}
			checkValues(t, modelResult(t, w, m), sample.Expected)
		})
	}
}

func TestWaveFreezeThreshold(t *testing.T) {
	d := native.SkillDamage{Stats: map[string]float64{"ColdAverage": 1, "FreezeReadyPct": 40}}
	f := frostMeter{threshold: 100, amount: 39}
	if f.hit(d, 1, 10) || !f.hit(d, 2, 10) {
		t.Fatal("Готовность к заморозке проверяется перед попаданием")
	}
	d.Stats["HitChance"] = 0
	f = frostMeter{threshold: 100, amount: 65}
	if f.hit(d, 1, 10) {
		t.Fatal("Промах не замораживает")
	}
}

func TestBarrierEvents(t *testing.T) {
	w, m := rotationModel(t)
	a := rotationGem("SkillGemArcticArmour", 1)
	w.Gems = append(w.Gems, gem{ID: a.ID, Damage: map[int][]any{1: {"cold", 3.0, 5.0}}})
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{a}})
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SpiritReserved": 30, "ArcticStages": 2, "ArcticExplosions": 0})
	m.Config["meleeHitsPerSecond"] = build.ConfigValue{Value: "4"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"ArcticStages": 0, "ArcticExplosions": 8, "Group1Uses": r.Stats["Group1Uses"], "RotationManaSpent": r.Stats["RotationManaSpent"]})
	m.Config["arcticInitialStages"] = build.ConfigValue{Value: "20"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"ArcticExplosions": 10, "Group2TriggeredCasts": 10})
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "0"}
	if modelResult(t, w, m).Stats["ArcticExplosions"] > 0 {
		t.Fatal("Взрывы без резерва духа")
	}
}

func TestDotWindows(t *testing.T) {
	var v dotWindow
	v.apply(1, 3, 10)
	v.apply(3, 3, 10)
	v.apply(9, 3, 10)
	if v.seconds != 6 {
		t.Fatal(v.seconds)
	}
	w, m := supportModel(t)
	for _, sample := range []struct {
		name     string
		settings map[string]string
		damage   float64
	}{
		{"Contagion", map[string]string{"contagionSpreads": "4", "enemyChaosResist": "50"}, 1184.0 / 60 * 4 * .5 * .9},
		{"Tornado", map[string]string{"tornadoCold": "true", "enemyColdResist": "50"}, (2763.0 + 3683*.5) / 60 * .925},
	} {
		id := "Metadata/Items/Gems/SkillGem" + sample.name
		w.Gems = []gem{{ID: id}}
		m.Groups[0].Gems[0].ID = id
		m.Config = map[string]build.ConfigValue{}
		for k, x := range sample.settings {
			m.Config[k] = build.ConfigValue{Value: x}
		}
		checkValues(t, modelResult(t, w, m), map[string]float64{"FullDotDPS": sample.damage})
	}
}

func TestZombieArrival(t *testing.T) {
	w, m := rotationModel(t)
	m.Groups[0].Gems[0] = rotationGem("SkillGemRaiseZombie", 10)
	m.Config = map[string]build.ConfigValue{"minionTravelSeconds": {Value: "2"}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"SummonedAttacks": 5, "SummonedAttackSeconds": 7.4})
	m.Config["minionLifetime"] = build.ConfigValue{Value: "1"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 0, "SummonedAttacks": 0})
}
