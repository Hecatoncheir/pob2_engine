package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
)

func TestClientColourThresholds(t *testing.T) {
	var m build.Model
	for i := 0; i <= 10; i++ {
		e := native.Encounter{Conditions: native.Conditions{}}
		clientConditions(m, &calculation.Result{}, e)
		if e.Conditions["fiveRed"] != (i >= 5) || e.Conditions["tenRed"] != (i >= 10) || e.Conditions["fiveBlue"] {
			t.Fatal(i, e.Conditions)
		}
		r, err := native.AllocatedWithConditions("Warrior", 0, []int{4547, 34473}, nil, nil, e.Conditions)
		if err != nil {
			t.Fatal(err)
		}
		expected := 0.
		if i >= 5 {
			expected = 2
		}
		if v := r.Modifiers.Resolve("FireResistMax", nil).Base; v != expected {
			t.Fatal(i, v)
		}
		m.Groups = append(m.Groups, build.Group{Gems: []build.Gem{{ID: frostboltID}, {ID: "Metadata/Items/Gem/SupportGemAhuanasAid"}}})
	}
}

func TestClientSkillScope(t *testing.T) {
	m := build.Model{MainGroup: 1, Groups: []build.Group{
		{Enabled: true, Gems: []build.Gem{{ID: frostboltID, Enabled: true}}},
		{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gems/SkillGemHeraldOfIce", Enabled: true}}},
	}}
	e := native.Encounter{Distance: 6, Conditions: native.Conditions{}}
	clientConditions(m, &calculation.Result{}, e)
	if !e.Conditions["coldSkill"] || !e.Conditions["spellSkill"] || !e.Conditions["heraldIce"] || e.Conditions["heraldSkill"] || e.Conditions["beyondSixMetres"] {
		t.Fatal(e.Conditions)
	}
	m.Groups[1].Enabled = false
	e.Distance = 6.01
	clientConditions(m, &calculation.Result{}, e)
	if e.Conditions["activeHerald"] || e.Conditions["heraldIce"] || !e.Conditions["beyondSixMetres"] {
		t.Fatal(e.Conditions)
	}
}

func TestClientSupportMajorityCost(t *testing.T) {
	// Одна синяя поддержка в первой группе уменьшает затраты обеих групп.
	var fixture struct {
		Client, Tree, Formula, Support string
		Costs                          []struct{ Base, Want float64 }
	}
	raw, err := os.ReadFile("../../testdata/native/client_passives.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if v := LeagueVersion(); v.Client != fixture.Client || v.Tree != fixture.Tree || formulaVersion != fixture.Formula || len(fixture.Costs) == 0 {
		t.Fatal(v, fixture)
	}
	m := build.Model{Groups: []build.Group{{Gems: []build.Gem{{ID: frostboltID}, {ID: fixture.Support}}}, {Gems: []build.Gem{{ID: frostboltID}}}}}
	for _, tc := range fixture.Costs {
		r := calculation.Result{Stats: map[string]float64{"BaseManaCost": tc.Base, "ManaCost": tc.Base}}
		r.Modifiers.Add("SupportMajority", modifier.Base, 1, "tree")
		supportColours(m, &r)
		finalSkillCosts(&r)
		finalSkillCosts(&r)
		if r.Stats["ManaCost"] != tc.Want {
			t.Fatal(r.Stats)
		}
	}
}

func TestClientBloodMagic(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"BaseManaCost": 100, "ManaCost": 100}}
	r.Modifiers.Add("BloodMagic", modifier.Base, 1, "tree.51749")
	r.Modifiers.Add("CostEfficiency", modifier.Increase, 25, "tree")
	pools, err := resource.Calculate("Warrior", 30, 10, 10, &r.Modifiers)
	finalSkillCosts(&r)
	if err != nil || pools.Mana.Maximum != 0 || r.Stats["ManaCost"] != 0 || r.Stats["LifeCost"] != 80 {
		t.Fatal(pools, r.Stats, err)
	}
}

func TestClientElementalGains(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	for _, stat := range []string{"DamageMin", "DamageMax"} {
		for element, base := range map[string]float64{"physical": 100, "fire": 200, "cold": 50, "chaos": 400} {
			r.Modifiers.Add(stat+"."+element, modifier.Base, base, "skill")
		}
	}
	r.Modifiers.Add("ElementalAsExtraLightning", modifier.Base, 6, "tree")
	r.Modifiers.Add("PhysicalAsExtraLightning", modifier.Base, 8, "tree")
	r.Modifiers.Add("ElementalAsExtraFire", modifier.Base, 6, "tree")
	applyGains(&r)
	for element, want := range map[string]float64{"fire": 215, "lightning": 23, "cold": 50, "physical": 100, "chaos": 400} {
		if v := r.Modifiers.Resolve("DamageMin", modifier.Scope{element: true}).Base; v != want {
			t.Fatal(element, v, r.Modifiers)
		}
	}
}

func TestClientWarningSource(t *testing.T) {
	n := native.Node{Position: 2877, ClientEffects: []native.ClientEffect{{Line: "Offering", Pending: true}}}
	var r calculation.Result
	missingPassives(&r, []native.Node{n})
	if len(r.Issues) != 1 || r.Issues[0].Path != "tree.2877" || r.Issues[0].Code != "unsupported" {
		t.Fatal(r.Issues)
	}
}
