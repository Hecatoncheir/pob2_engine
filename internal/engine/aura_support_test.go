package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"math"
	"testing"
)

func TestPlayerAuraStats(t *testing.T) {
	for _, tc := range []struct {
		id, key string
		want    float64
	}{
		{"PurityOfFire", "FireResist", 39}, {"PurityOfLightning", "LightningResist", 39}, {"PurityOfIce", "ColdResist", 39}, {"Impurity", "ChaosResist", 25}, {"Discipline", "EnergyShield", 104}, {"Warmth", "LifeRecoupPct", 25}, {"Warmth", "ManaRecoupPct", 12},
	} {
		t.Run(tc.id+tc.key, func(t *testing.T) {
			w, m := supportModel(t)
			m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}}
			before := modelResult(t, w, m).Stats
			gem := rotationGem("SkillGem"+tc.id, 10)
			gem.Quality = 20
			m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{gem}})
			r := modelResult(t, w, m)
			if delta := r.Stats[tc.key] - before[tc.key]; delta != tc.want {
				t.Fatalf("%s +%g, ожидалось +%g, %v", tc.key, delta, tc.want, r.Issues)
			}
		})
	}
}

func TestDefensiveCurseConditions(t *testing.T) {
	w, m := supportModel(t)
	m.Config = map[string]build.ConfigValue{"enemyLevel": {Value: "40"}, "incomingInterval": {Value: "1"}, "fireHit": {Value: "300"}}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{rotationGem("SkillGemEnfeeble", 10), {ID: "Metadata/Items/Gem/SupportGemFocusedCurse", Level: 1, Enabled: true}}})
	before := modelResult(t, w, m).Stats
	m.Config["enemyCursedByYou"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnfeeblePlayerDelay": .75, "ActiveCurses": 1, "EnfeeblePlayerMagnitude": 24})
	if before["EstimatedHitTaken"] <= 0 || math.Abs(r.Stats["EstimatedHitTaken"]-before["EstimatedHitTaken"]*.76) > .01 {
		t.Fatalf("Урон от проклятой цели %g → %g", before["EstimatedHitTaken"], r.Stats["EstimatedHitTaken"])
	}
	m.Groups[1].Gems = []build.Gem{rotationGem("SkillGemTemporalChains", 10)}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyAilmentDurationMultiplier": 4.0 / 3, "EnemyActionSpeedMultiplier": .51})
	if math.Abs(enemyHitInterval(m, r.Stats)-1/.51) > .0001 {
		t.Fatal("Не учтено замедление атак")
	}
}

func TestLevelAndCooldownSupports(t *testing.T) {
	w, m := supportModel(t)
	w.Gems[0].Damage[11] = []any{"cold", 45.0, 66.0}
	plain := modelResult(t, w, m).Stats
	m.Groups[0].Gems = append(m.Groups[0].Gems, rotationGem("SupportGemColdMastery", 1))
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EffectiveGemLevel": 11})
	if r.Stats["DirectHitDPS"] <= plain["DirectHitDPS"] {
		t.Fatalf("Урон с уровнем %g → %g, база %g → %g", plain["DirectHitDPS"], r.Stats["DirectHitDPS"], plain["base.cold.max"], r.Stats["base.cold.max"])
	}
	m.Groups[0].Gems[1] = rotationGem("SupportGemHourglass", 1)
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Cooldown": 10})
	if r.Stats["FullDPS"] >= plain["FullDPS"] {
		t.Fatal("Не учтено время перезарядки")
	}
	m.Groups[0].Gems[1].Enabled = false
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": plain["FullDPS"]})
}

func TestWarmthQualitySpeedsRecoup(t *testing.T) {
	w, m := supportModel(t)
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}}
	aura := rotationGem("SkillGemWarmth", 10)
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{aura}})
	base := modelResult(t, w, m)
	checkValues(t, base, map[string]float64{"RecoupSeconds": 8 / 1.30})
	m.Groups[len(m.Groups)-1].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"RecoupSeconds": 8 / 1.40, "LifeRegenPerSecond": base.Stats["LifeRegenPerSecond"],
	})
}
