package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestCriticalSupportsAndQuality(t *testing.T) {
	for _, tc := range []struct {
		id               string
		crit, bonus, dps float64
	}{
		{"Supercritical", 9.6, 175, 68.62},
		{"PinpointCritical", 19.2, 70, 66.646},
		{"ControlledDestruction", 0, 100, 76.25},
	} {
		w, m := supportModel(t)
		m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: "Metadata/Items/Gems/SupportGem" + tc.id, Level: 1, Enabled: true})
		checkValues(t, modelResult(t, w, m), map[string]float64{"CritChance": tc.crit, "CritBonus": tc.bonus, "TotalDPS": tc.dps})
	}
	w, m := supportModel(t)
	m.Groups[0].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{"TotalDPS": 65.8, "QualityPierced": 20})
	m.Config = map[string]build.ConfigValue{"piercedEnemy": {Value: "true"}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"TotalDPS": 79.1})
}

func TestDamageConditions(t *testing.T) {
	w, m := supportModel(t)
	m.Config = map[string]build.ConfigValue{"hitsPerUse": {Value: "2"}, "enemyColdResist": {Value: "50"}, "customMods": {Value: "Damage Penetrates 30% Cold Resistance"}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"TotalDPS": 105.28, "FullDPS": 101.0688, "HitDPS": 65.8})
	for key, value := range map[string]string{"enemyColdResist": "101", "hitsPerUse": "0", "witheredStacks": "2.5", "enemyMoving": "maybe", "poisonChance": "-1", "enemyAilmentThreshold": "NaN"} {
		m.Config = map[string]build.ConfigValue{key: {Value: value}}
		r := modelResult(t, w, m)
		checkWarning(t, r, "config."+key)
		if _, ok := r.Stats["FullDPS"]; ok {
			t.Errorf("посчитан DPS с неверным условием %s", key)
		}
	}
}

func TestSupportBleedAndPoison(t *testing.T) {
	w, m := maceBuild(t)
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["bleedChance"] = build.ConfigValue{Value: "100"}
	m.Config["poisonChance"] = build.ConfigValue{Value: "40"}
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: "Metadata/Items/Gems/SupportGemComorbidity", Level: 1, Enabled: true})
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"BleedChancePerAttempt": 100, "PoisonChancePerAttempt": 40, "PoisonDuration": 3.2})
	if r.Stats["PoisonStacks"] <= 1 {
		t.Fatal("не учтено второе отравление")
	}
	m.Config["enemyMoving"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"BleedDPS": 2 * r.Stats["BleedDPS"]})
	m.Config["poisonChance"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"PoisonDPS": 0})
}

func TestGroupRotation(t *testing.T) {
	w, m := supportModel(t)
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "8"}}
	other := m.Groups[0]
	m.Groups = append(m.Groups, other)
	checkValues(t, modelResult(t, w, m), map[string]float64{"CycleSeconds": 1.6, "FullDPS": 65.8, "Group1DPS": 32.9, "Group2DPS": 32.9, "DPSGroups": 2})
	m.Groups[1].ExcludeFromDPS = true
	checkValues(t, modelResult(t, w, m), map[string]float64{"CycleSeconds": .8, "DPSGroups": 1, "FullDPS": 65.8, "Group1DPS": 65.8})
	m.Groups[0].ExcludeFromDPS = true
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"TotalDPS": 65.8})
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("группы исключены из ротации")
	}
	m.Groups[0].Enabled = false
	m.Groups[1].ExcludeFromDPS = false
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FullDPS": 65.8, "Group2DPS": 65.8})
	if _, ok := r.Stats["TotalDPS"]; ok {
		t.Fatal("отключённое умение не должно давать урон")
	}
}
