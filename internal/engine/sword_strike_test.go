package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func testSwordStrike(t *testing.T, name string) (*Workbench, build.Model) {
	t.Helper()
	w, m := pairedSwords(t)
	id := "Metadata/Items/Gems/SkillGem" + name
	m.Groups[0].Gems[0].ID = id
	w.Gems = []gem{{ID: id}}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "6"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	return w, m
}

func TestSkewerPair(t *testing.T) {
	w, m := testSwordStrike(t, "Skewer")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"InflictedWeaknesses": 2, "SkewerWeaknessPct": 8, "EnemyLightStuns": 1, "AverageDamage": 22, "OffHandAverageDamage": 45, "Group1OffHandHits": r.Stats["Group1Uses"], "FullDPS": 67 * r.Stats["Group1Uses"] / 6})
	assertDamageBins(t, r.CombatLog)
	m.Config["openWeakness"] = build.ConfigValue{Value: "true"}
	m.Config["enemyHeavyStunned"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"SkewerWeaknessPct": 16, "InflictedWeaknesses": 2, "FullDPS": 1.2 * r.Stats["FullDPS"]})
	m.Config["heavyStunEventRate"] = build.ConfigValue{Value: "10"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"InflictedWeaknesses": 6})
	delete(m.Slots, "Weapon 2")
	delete(m.Config, "heavyStunEventRate")
	checkValues(t, modelResult(t, w, m), map[string]float64{"InflictedWeaknesses": 1, "AverageDamage": 17})
}

func TestWeaknessBounds(t *testing.T) {
	w := swordWeakness{maximum: 500, top: 70, width: 8, count: 2, applied: 1, bleeding: true}
	for _, v := range []struct {
		life, at float64
		open     bool
	}{{351, 1, false}, {350, 1, true}, {310, 1, true}, {309, 1, false}, {300, 2, true}, {299, 2, false}, {0, 100, false}} {
		w.life = v.life
		if w.active(v.at) != v.open {
			t.Fatal(v)
		}
	}
}

func TestSandScour(t *testing.T) {
	w, m := testSwordStrike(t, "SandScour")
	m.Config["holdSandScour"] = build.ConfigValue{Value: "true"}
	m.Config["enemyPrimedForStun"] = build.ConfigValue{Value: "true"}
	m.Groups[0].Gems[0].Quality = 20
	initial := modelResult(t, w, m)
	checkValues(t, initial, map[string]float64{"SandScourSandStances": 1, "SandScourStunBonusPct": 30, "SandScourCrushes": 1, "FlashBlindMagnitude": 20, "Group1ReadiedDiskHits": 0})
	m.Config["frenzyCharges"] = build.ConfigValue{Value: "1"}
	m.Config["sandScourDisks"] = build.ConfigValue{Value: "3"}
	m.Config["sandDiskContactSeconds"] = build.ConfigValue{Value: "0.3"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SandScourDisksCreated": 3, "Group1ReadiedDiskHits": 6, "FrenzyChargesSpent": 1, "SandScourCrushes": 1, "FullDPS": initial.Stats["FullDPS"] + 4})
	assertDamageBins(t, r.CombatLog)
	m.Config["sandDiskContactSeconds"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FrenzyChargesSpent": 1, "Group1ReadiedDiskHits": 0, "FullDPS": initial.Stats["FullDPS"]})
}

func TestSwordMiss(t *testing.T) {
	for _, name := range []string{"Skewer", "SandScour"} {
		w, m := testSwordStrike(t, name)
		m.Config["hitChance"] = build.ConfigValue{Value: "0"}
		m.Config["enemyPrimedForStun"] = build.ConfigValue{Value: "true"}
		r := modelResult(t, w, m)
		for _, k := range []string{"InflictedWeaknesses", "FlashBlindActiveSeconds", "SandScourCrushes", "FullDPS"} {
			if r.Stats[k] != 0 {
				t.Fatal(name, k, r.Stats[k])
			}
		}
	}
}
