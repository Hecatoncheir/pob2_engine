package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"testing"
)

func TestGrenadeHeat(t *testing.T) {
	w, m := salvo(t, "ClusterGrenade")
	m.Config["clusterGrenadeHits"] = build.ConfigValue{Value: "1"}
	m.Config["initialHeat"] = build.ConfigValue{Value: "4"}
	cold := modelResult(t, w, m)
	m.Config["initialHeat"] = build.ConfigValue{Value: "5"}
	hot := modelResult(t, w, m)
	m.Config["consumedHeat"] = build.ConfigValue{Value: "true"}
	always := modelResult(t, w, m)
	checkValues(t, hot, map[string]float64{"HeatSpent": 5, "HeatRemaining": 0})
	if cold.Stats["HeatSpent"] != 0 || cold.Stats["FullDPS"] >= hot.Stats["FullDPS"] || hot.Stats["FullDPS"] >= always.Stats["FullDPS"] {
		t.Fatal(cold.Stats["FullDPS"], hot.Stats["FullDPS"], always.Stats["FullDPS"], hot.Issues)
	}
	f := fight{}
	f.bolts.heat = 5
	g := &damageGroup{}
	g.damage.Stats = hot.Stats
	f.launch(g, 1)
	f.launch(g, 1)
	if f.grenades[0].heatFire != 50 || f.grenades[1].heatFire != 0 {
		t.Fatal(f.grenades)
	}
}
func TestSulphite(t *testing.T) {
	w, m := salvo(t, "SulphiteGrenade", "ExplosiveShot")
	active := modelResult(t, w, m)
	m.Config["outsideSulphite"] = build.ConfigValue{Value: "true"}
	absent := modelResult(t, w, m)
	checkValues(t, active, map[string]float64{"SulphiteLightningPct": 30, "SulphiteResistancePct": 15, "SulphiteMovementPct": 10, "ElectrocuteMultiplier": 3.4})
	if active.Stats["FullDPS"] <= absent.Stats["FullDPS"] || absent.Stats["SulphiteActiveSeconds"] != 0 || active.Stats["SulphiteActiveSeconds"] <= 0 || active.Stats["SulphiteActiveSeconds"] > 10-active.Stats["Group1FirstHitSeconds"]+1e-8 {
		t.Fatal(active.Stats["FullDPS"], absent.Stats["FullDPS"], active.Stats["SulphiteActiveSeconds"], active.Issues)
	}
}

func TestFlashBlind(t *testing.T) {
	w, m := salvo(t, "FlashGrenade", "ExplosiveShot")
	delete(m.Config, "hitChance")
	m.Config["enemyEvasion"] = build.ConfigValue{Value: "1500"}
	active := modelResult(t, w, m)
	m.Config["enemyBlinded"] = build.ConfigValue{Value: "false"}
	absent := modelResult(t, w, m)
	checkValues(t, active, map[string]float64{"FlashBlindPct": 20, "FlashBlindMS": 4000, "StunBuildupPct": 600})
	if active.Stats["FullDPS"] <= absent.Stats["FullDPS"] || active.Stats["FlashBlindActiveSeconds"] <= 0 || absent.Stats["FlashBlindActiveSeconds"] != 0 {
		t.Fatal(active.Stats["FullDPS"], absent.Stats["FullDPS"], active.Stats["FlashBlindActiveSeconds"], active.Stats["HitChance"], active.Stats["EffectiveAccuracy"], active.Stats["EnemyEvasion"], active.Issues)
	}
}

func TestOilDurationAndDetonation(t *testing.T) {
	w, m := salvo(t, "OilGrenade")
	delete(m.Config, "igniteChance")
	dry := modelResult(t, w, m)
	checkValues(t, dry, map[string]float64{"OilSlowPct": 40, "OilSlowSeconds": 10 - dry.Stats["Group1FirstHitSeconds"], "OilBurnSeconds": 0})
	m.Config["oilIgnitedGround"] = build.ConfigValue{Value: "true"}
	burning := modelResult(t, w, m)
	checkValues(t, burning, map[string]float64{"OilSlowSeconds": 0, "OilBurnSeconds": dry.Stats["OilSlowSeconds"], "OilIgniteFactor": 1.5})
	if burning.Stats["OilIgniteDPS"] <= 0 || burning.Stats["FullDPS"] <= dry.Stats["FullDPS"] {
		t.Fatal(burning.Issues)
	}
	w, m = salvo(t, "OilGrenade", "ExplosiveShot")
	m.Config["oilImpactSeconds"] = build.ConfigValue{Value: "0"}
	hit := modelResult(t, w, m)
	checkValues(t, hit, map[string]float64{"OilSlowSeconds": hit.Stats["Group2FirstHitSeconds"] - hit.Stats["Group1FirstHitSeconds"], "OilBurnSeconds": 10 - hit.Stats["Group2FirstHitSeconds"]})
}
