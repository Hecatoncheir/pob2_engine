package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Входы и ожидаемые величины фиксированы независимо от результата расчёта.
// Проверяем узел вместе с условиями открытия, без прибавок от пути к нему.
type passiveSample struct {
	ID, Asc           int
	Hero, Key, Output string
	Nodes             []int
	Flags             []string
	Raw               map[string]int
	Inputs            map[string]float64
	Want              float64
}

func (a passiveSample) conditions() native.Conditions {
	flags := native.Conditions{}
	for _, flag := range a.Flags {
		key, no := strings.CutPrefix(flag, "!")
		flags[key] = !no
	}
	return flags
}

func (a passiveSample) modifiers(t *testing.T, flags native.Conditions) modifier.List {
	t.Helper()
	var extra, mods modifier.List
	extra.Add("CurrentRage", modifier.Base, a.Inputs["currentRage"], "input")
	tree, err := native.AllocatedWithConditions(a.Hero, a.Asc, a.Nodes, nil, extra, flags)
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range tree.Nodes {
		if node.Position == a.ID {
			a.verify(t, node)
		}
	}
	for _, m := range tree.Modifiers {
		if m.Source == fmt.Sprintf("tree.%d", a.ID) {
			mods = append(mods, m)
		}
	}
	if len(mods) == 0 {
		t.Fatal("Узел не применён", tree.Issues)
	}
	return mods
}

func (a passiveSample) verify(t *testing.T, n native.Node) {
	t.Helper()
	if n.ID != a.Key || n.Unknown != 0 {
		t.Fatal(n.ID, n.Unknown)
	}
	for stat, want := range a.Raw {
		found := false
		for _, e := range n.ClientEffects {
			got, ok := e.Stats[stat]
			if ok && got == want && e.Scenario && !e.Pending {
				found = true
			}
		}
		if !found {
			t.Errorf("Свойство %s=%d не найдено у %s", stat, want, n.ID)
		}
	}
}

func (a passiveSample) simulation(flags native.Conditions, mods modifier.List) (float64, bool) {
	m := combatTestModel(a.Inputs)
	for key, v := range flags {
		if v {
			m.Config[key] = build.ConfigValue{Type: "check", Value: "true"}
		}
	}
	s := map[string]float64{"Life": 1000, "Mana": 500, "Str": 80, "LifeFlaskAmount": 130,
		"PhysicalAverage": 100, "LightningAverage": 75, "AverageDamage": 250, "CritChance": 25, "IgniteDuration": 4,
		"CompanionWeaponBase": 200, "EstimatedPhysicalHitTaken": 100, "EstimatedChaosHitTaken": 50, "EstimatedHitTaken": 150, "DeflectedDamagePrevented": 40}
	r := calculation.Result{Modifiers: mods, Stats: s}
	if a.ID == 9290 {
		r.Modifiers.Add("BleedMagnitude", modifier.Increase, 30, "input")
	}
	if a.ID == 3188 {
		r.Modifiers.Add("BodyBaseArmour", modifier.Base, 500, "input")
	}
	initialConditions(m, flags)
	applyCounters(m, &r, native.Encounter{})
	clientCombat(m, &r, flags)
	clientRecovery(m, &r)
	c := clientScenario{m: m, s: s, mods: r.Modifiers, flags: flags, seconds: 10}
	c.beforeIncoming()
	if a.Output == "RechargeArchonTriggers" {
		p := passiveFight{stats: s}
		p.windows(m, r.Modifiers)
	}
	clientScenarios(m, &r, flags, nil)
	return a.measure(&r)
}

func (a passiveSample) measure(r *calculation.Result) (float64, bool) {
	s := r.Stats
	switch a.Output {
	case "LifeRegenPerSecond":
		native.Rates(1, s, &r.Modifiers)
	case "RotationWitheredTakenPct":
		s["RotationSeconds"] = a.Inputs["rotationSeconds"]
		d := native.SkillDamage{Stats: map[string]float64{"ChaosAverage": 100}, Mods: r.Modifiers}
		_, _, common := contributions([]*damageGroup{{damage: d, rate: 1}}, s)
		return common.WitheredTaken(0), true
	case "CriticalStun":
		d := native.SkillDamage{Stats: map[string]float64{"CritChance": 100}, Mods: r.Modifiers}
		return d.HeavyStun(100, false, false), true
	case "AggravatedBleedPct":
		d := native.SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100, "AttackDamagePct": 100}, Mods: r.Modifiers, Target: native.Target{Chance: map[string]float64{"Bleed": 100}, HitsPerUse: 1}}
		d.Calculate(1, s)
	case "CompanionLifeLeechGenerated":
		f := fight{seconds: 10}
		f.life.generated = 75
		f.finish(nil, r)
	}
	v, ok := s[a.Output]
	return v, ok
}

func TestAllScenarioPassives(t *testing.T) {
	data, err := os.ReadFile("../../testdata/native/scenario_passives.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []passiveSample
	if err = json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != 319 {
		t.Fatal(len(cases))
	}
	seen := map[string]bool{}
	for _, a := range cases {
		seen[a.Key] = true
		t.Run(fmt.Sprintf("%d_%s", a.ID, a.Output), func(t *testing.T) {
			flags := a.conditions()
			mods := a.modifiers(t, flags)
			got, ok := a.simulation(flags, mods)
			if !ok || math.IsNaN(got) || math.Abs(got-a.Want) > 1e-8 {
				t.Errorf("получено %.10g (есть %t), ожидается %.10g", got, ok, a.Want)
			}
			base, exists := a.simulation(a.conditions(), nil)
			t.Logf("scenario-value %d %s %.12g %t %.12g", a.ID, a.Output, got, exists, base)
			if exists && ok && math.Abs(got-base) < 1e-8 {
				t.Errorf("узел не изменил результат %.10g", got)
			}
		})
	}
	page, err := native.ListCoverage(native.CoverageQuery{Kind: "scenario"})
	if err != nil || len(seen) != 277 || page.Total != len(seen) {
		t.Fatal(len(seen), page.Total, err)
	}
}
