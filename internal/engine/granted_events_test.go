package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type grantedExample struct {
	Gem, ID, Partner string
	Config           map[string]string
	Stats            map[string]float64
}

func TestGrantedWindows(t *testing.T) {
	var ref struct {
		Client, Tree, Formula string
		Level                 int
		Cases                 []grantedExample
	}
	raw, err := os.ReadFile("../../testdata/native/trigger_windows.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	v := LeagueVersion()
	if v.Client != ref.Client || v.Tree != ref.Tree || formulaVersion != ref.Formula {
		t.Fatal("Условия проверки требуют пересмотра", v)
	}
	for _, item := range ref.Cases {
		t.Run(item.Gem, func(t *testing.T) {
			item.check(t, ref.Level)
		})
	}
}

func (item grantedExample) check(t *testing.T, level int) {
	t.Helper()
	w, m := rotationModel(t)
	a := rotationGem("SkillGem"+item.Gem, level)
	if item.ID != "" {
		a.ID = item.ID
	}
	if item.Partner != "" {
		m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{rotationGem("SkillGem"+item.Partner, level)}})
	}
	w.Gems = append(w.Gems, gem{ID: a.ID})
	m.Groups[0].Gems = []build.Gem{a}
	m.Config = map[string]build.ConfigValue{}
	for k, v := range item.Config {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	r := modelResult(t, w, m)
	checkValues(t, r, item.Stats)
	requireNoGemLimit(t, r)
}

func TestGrantedNoSource(t *testing.T) {
	w, m := rotationModel(t)
	a := rotationGem("SkillGemTriggeredBoneShrapnelOnPin", 10)
	w.Gems = append(w.Gems, gem{ID: a.ID})
	m.Groups[0].Gems = []build.Gem{a}
	r := modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 || r.Stats["Group1TriggeredCasts"] != 0 {
		t.Fatal("Урон без обездвиживания")
	}
	checkValues(t, r, map[string]float64{"Group1GrantedAverage": 98.5})
}

func TestGrantedClockStocks(t *testing.T) {
	g := &damageGroup{damage: native.SkillDamage{Stats: map[string]float64{"StoredUses": 2, "Cooldown": 1}}}
	v := grantedClock{hit: g, chance: 1, charge: -1, projectileCount: 1, stock: useStock{stock: 2}}
	f := fight{seconds: 4}
	for _, now := range []float64{0, .1, .9, 1, 1.1, 2} {
		f.now = now
		v.trigger(&f)
	}
	if g.uses != 4 || len(f.attacks) != 4 {
		t.Fatal(g.uses, len(f.attacks))
	}
}

func TestGrantedPriorTiming(t *testing.T) {
	const old = "92a066282ea991351e757cdb270c60af2173631851c7b06054799c1585f8a396"
	if formulaRevision("61") != old || !previousSnapshot(old) || revision() == old {
		t.Fatal(formulaRevision("61"))
	}
}

func TestCurseTriggeredDamage(t *testing.T) {
	for _, tc := range []struct {
		id         string
		dps, decay float64
	}{
		{"Gem/SupportGemDecayingHex", 0, 2500.0 / 60 * 8},
		{"Gem/SupportGemWastingHex", 3618.0 / 60 * .8, 0},
		{"Gems/SupportGemImpendingDoomTwo", 10.65, 0},
		{"Gem/SupportGemDoedresUndoing", 24.4, 0},
	} {
		t.Run(tc.id, func(t *testing.T) {
			w, m := rotationModel(t)
			a := build.Gem{ID: "Metadata/Items/Gem/SkillGemElementalWeakness", Level: 10, Enabled: true}
			b := build.Gem{ID: "Metadata/Items/" + tc.id, Level: 1, Enabled: true}
			w.Gems = append(w.Gems, gem{ID: a.ID}, gem{ID: b.ID, Support: true})
			m.Groups[0].Gems = []build.Gem{a, b}
			m.Config = map[string]build.ConfigValue{"enemyLevel": {Value: "25"}, "rotationSeconds": {Value: "10"}, "enemyCursedByYou": {Value: "true"}}
			r := modelResult(t, w, m)
			checkValues(t, r, map[string]float64{"FullDPS": tc.dps})
			if tc.decay > 0 {
				checkValues(t, r, map[string]float64{"DecayApplied": tc.decay})
			}
			checkIneligibleHex(t, w, m)
		})
	}
}

func TestCurseExpiryAndKills(t *testing.T) {
	h := hexEvent{action: clientmeta.Action{Cooldown: map[int][2]int{1: {3, 150}}}, level: 1, seconds: 1}
	if h.killBursts(0) != 0 || h.killBursts(100) != 9 {
		t.Fatal(h.killBursts(100))
	}
	if timedCount(-.01, 2, 6) != 0 || timedCount(0, 2, 6) != 1 || timedCount(.5, 2, 6) != 2 || timedCount(3, 2, 6) != 6 {
		t.Fatal("Нарушена длительность взрыва")
	}
}

func TestSupportWardBase(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"MaxRunicWard": 509}}
	r.Modifiers.Add("MaxWardCostPct", modifier.Base, 20, "support")
	r.Modifiers.Add("WardPhysical", modifier.Base, 15, "support")
	r.Modifiers.Add("WardCold", modifier.Base, 15, "support")
	applySupportParameters(build.Model{}, &r)
	checkValues(t, r, map[string]float64{"WardCost": 101, "WardAddedPhysical": 15.15, "WardAddedCold": 15.15})
	if r.Modifiers.Resolve("AddedMin", modifier.Scope{"cold": true}).Base != 15.15 {
		t.Fatal("Не учтён холод")
	}
}

func TestStormLimitAndRange(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	m := build.Model{Config: map[string]build.ConfigValue{"stormDistance": {Value: "20"}, "stormAge": {Value: "15"}}}
	r.Modifiers.Add("StormSpeed", modifier.Base, 25, "support")
	r.Modifiers.Add("StormSpeed", modifier.More, 60, "support")
	for key, n := range map[string]float64{"StormFromCaster": 1, "StormTargetable": 1, "StormAreaCap": 100, "StormAreaSecond": 10} {
		r.Modifiers.Add(key, modifier.Base, n, "support")
	}
	applySupportParameters(m, &r)
	checkValues(t, r, map[string]float64{"StormAreaGainPct": 100, "StormSpeedMetres": 4, "StormArrivalSeconds": 5, "StormTravelMetres": 20})
}

func requireNoGemLimit(t *testing.T, r calculation.Result) {
	t.Helper()
	for _, issue := range r.Issues {
		if issue.Code == "unsupported" {
			t.Error(issue)
		}
	}
}

func checkIneligibleHex(t *testing.T, w *Workbench, m build.Model) {
	t.Helper()
	for _, k := range []string{"enemyCursedByYou", "support", "level"} {
		m.Config["enemyCursedByYou"] = build.ConfigValue{Value: "true"}
		m.Groups[0].Gems[1].Enabled = k != "support"
		if k == "enemyCursedByYou" {
			delete(m.Config, k)
		}
		if k == "level" {
			m.Config["enemyLevel"] = build.ConfigValue{Value: "90"}
		}
		r := modelResult(t, w, m)
		if r.Stats["FullDPS"] != 0 || r.Stats["DecayApplied"] != 0 {
			t.Error("Порча без подходящей цели", k)
		}
	}
}
