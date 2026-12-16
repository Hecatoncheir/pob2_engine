package engine

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestEncounterEstimates(t *testing.T) {
	var cases struct {
		Client, Tree, Formula string
		Level                 int
		Scenarios             []struct {
			Kind                                      string
			Ailment, Electrocution, Freeze, HeavyStun float64
		}
	}
	raw, err := os.ReadFile("../../testdata/native/thresholds.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if cases.Client != clientmeta.ClientBuild() || cases.Tree != native.CurrentVersion() || cases.Formula != formulaVersion || len(cases.Scenarios) < 4 {
		t.Fatal(cases)
	}
	w, m := stormModel(t)
	m.Config["customMods"] = build.ConfigValue{Value: "Lightning damage from Hits Contributes to Electrocution Buildup"}
	m.Config["enemyLevel"] = build.ConfigValue{Value: strconv.Itoa(cases.Level)}
	for _, tc := range cases.Scenarios {
		m.Config["enemyProfile"] = build.ConfigValue{Value: tc.Kind}
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{"EstimatedAilmentThreshold": tc.Ailment, "EstimatedElectrocutionThreshold": tc.Electrocution, "TargetElectrocutionThreshold": tc.Electrocution, "EstimatedFreezeThreshold": tc.Freeze, "EstimatedHeavyStunThreshold": tc.HeavyStun})
		if r.Stats["EnemyLife"] != 0 || m.Config["enemyAilmentThreshold"].Value != "" {
			t.Fatal("Оценка подменила здоровье или исходный документ")
		}
		for _, issue := range r.Issues {
			if issue.Code == "missing" {
				t.Fatal(issue)
			}
		}
	}
}

func TestThresholdOverridesIndependent(t *testing.T) {
	w, m := stormModel(t)
	m.Config["customMods"] = build.ConfigValue{Value: "Lightning damage from Hits Contributes to Electrocution Buildup"}
	m.Config["enemyLife"] = build.ConfigValue{Value: "100000"}
	m.Config["enemyLifeMore"] = build.ConfigValue{Value: "70"}
	m.Config["enemyEnergyShield"] = build.ConfigValue{Value: "23000"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"EnemyLife": 170000, "EstimatedAilmentThreshold": 79967, "EstimatedElectrocutionThreshold": 159889})
	m.Config["enemyAilmentThreshold"] = build.ConfigValue{Value: "34000"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"TargetEnemyAilmentThreshold": 34000, "EstimatedElectrocutionThreshold": 159889})
	if r.Stats["EstimatedAilmentThreshold"] != 0 {
		t.Fatal("Ручной порог помечен как оценка")
	}
	m.Config["electrocutionThreshold"] = build.ConfigValue{Value: "42000"}
	delete(m.Config, "enemyAilmentThreshold")
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyLife": 170000, "EstimatedAilmentThreshold": 79967, "TargetElectrocutionThreshold": 42000})
	if r.Stats["EstimatedElectrocutionThreshold"] != 0 {
		t.Fatal("Ручной порог помечен как оценка")
	}
	delete(m.Config, "electrocutionThreshold")
	delete(m.Config, "shockChance")
	m.Config["thresholdMode"] = build.ConfigValue{Value: "manual"}
	r = modelResult(t, w, m)
	pending := map[string]bool{}
	for _, issue := range r.Issues {
		if issue.Code == "missing" {
			pending[issue.Path] = true
		}
	}
	if !pending["config.electrocutionThreshold"] || !pending["config.enemyAilmentThreshold"] {
		t.Fatal(pending)
	}
}

func TestCombatModesKeepOriginalInputs(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"initialShield": {Value: "100"}, "incomingInterval": {Value: "2"}, "hitRecently": {Value: "true"}}}
	if combatMode(m) != "combat" {
		t.Fatal("Не распознано начало ротации")
	}
	for _, mode := range []string{"manual", "opening", "combat"} {
		m.Config["combatMode"] = build.ConfigValue{Value: mode}
		r := calculation.Result{Stats: map[string]float64{}}
		out := prepareOpponent(m, &r)
		if (out.Config["incomingInterval"].Value != "") != (mode == "combat") {
			t.Fatal(mode)
		}
		if (out.Config["hitRecently"].Value == "true") != (mode != "opening") {
			t.Fatal(mode)
		}
		if m.Config["initialShield"].Value != "100" || m.Config["hitRecently"].Value != "true" {
			t.Fatal("Изменены сохранённые значения")
		}
	}
}

func TestAutomaticEncounterFields(t *testing.T) {
	m := build.Model{Level: 82, Config: map[string]build.ConfigValue{
		"enemyDistance":   {Type: "number", Value: "0"},
		"freezeThreshold": {Type: "number", Value: "321"},
	}}
	r := calculation.Result{Stats: map[string]float64{}}
	out := prepareOpponent(m, &r)
	hints := encounterDefaults(m, r.Stats)
	if len(m.Config) != 2 || out.Config["enemyDistance"].Value != "0" || out.Config["freezeThreshold"].Value != "321" {
		t.Fatal("Перезаписаны исходные условия", m.Config)
	}
	if hints["battleScenario"] != "basic" || hints["currentRage"] != float64(0) || hints["reloadRollSeconds"] != 0.75 || hints["enemyHeavyStunThreshold"] == nil {
		t.Fatal(hints)
	}
	if hints["enemyDistance"] != nil || hints["freezeThreshold"] != nil {
		t.Fatal("Введённые условия помечены как автоматические", hints)
	}
	m.Config["battleScenario"] = build.ConfigValue{Type: "string", Value: "custom"}
	m.Config["thresholdMode"] = build.ConfigValue{Type: "string", Value: "manual"}
	r = calculation.Result{Stats: map[string]float64{}}
	out = prepareOpponent(m, &r)
	if len(encounterDefaults(m, r.Stats)) != 0 || out.Config["currentRage"].Value != "" || out.Config["enemyHeavyStunThreshold"].Value != "" {
		t.Fatal("Автоматические поля остались в ручном режиме", out.Config)
	}
}
