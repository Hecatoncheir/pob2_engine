package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

func TestTargetSelectionAndOverride(t *testing.T) {
	w, m := maceBuild(t)
	delete(m.Config, "hitChance")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyLevel": 30, "HitChance": r.Stats["EstimatedHitChance"], "HitDPS": r.Stats["HitDPSBeforeAccuracy"] * r.Stats["HitChance"] / 100})
	m.Config["areaLevel"] = build.ConfigValue{Value: "24"}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "9"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyLevel": 24, "EnemyAccuracy": 176, "EnemyEvasion": 193, "AccuracyPenaltyPct": 90})
	m.Config["enemyLevel"] = build.ConfigValue{Value: "90"}
	m.Config["enemyBlinded"] = build.ConfigValue{Value: "true"}
	m.Config["enemyEvasion"] = build.ConfigValue{Value: "0"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyLevel": 90, "EnemyAccuracy": 2821 * .8, "EnemyEvasion": 0, "HitChance": 100})
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	m.Config["evadeChance"] = build.ConfigValue{Value: "0"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"HitChance": 0, "EvadeChance": 0, "HitDPS": 0})
	for _, k := range []string{"EstimatedHitChance", "EstimatedEvadeChance"} {
		if _, ok := r.Stats[k]; ok {
			t.Errorf("Ручной %s отмечен как оценка", k)
		}
	}
}

func TestRejectedEncounter(t *testing.T) {
	w, m := maceBuild(t)
	for k, v := range map[string]string{"enemyLevel": "1.5", "evadeChance": "101", "moving": "1", "physicalHit": "-1", "enemyAccuracy": "NaN"} {
		m.Config = map[string]build.ConfigValue{k: {Value: v}}
		r := modelResult(t, w, m)
		checkWarning(t, r, "config."+k)
		for _, stat := range []string{"HitChance", "HitDPS", "EvadeChance", "EnemyLevel"} {
			if _, ok := r.Stats[stat]; ok {
				t.Errorf("%s=%s, ошибочно рассчитан %s", k, v, stat)
			}
		}
	}
}
func TestWeaponConditionsFollowActiveSlot(t *testing.T) {
	w, m := maceBuild(t)
	delete(m.Slots, "Weapon 1 Swap")
	for i := 1; i <= 2; i++ {
		m.WeaponSet = i
		e, ok := w.encounter(m, &calculation.Result{})
		if !ok || e.Conditions["oneHandedMelee"] != (i == 1) || e.Conditions["twoHanded"] {
			t.Fatal(i, e)
		}
	}
}
