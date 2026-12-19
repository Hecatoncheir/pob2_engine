package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func grenadeCase(t *testing.T, name string) (*Workbench, build.Model) {
	t.Helper()
	w, m := grenadeBuild(t)
	id := "Metadata/Items/Gem/SkillGem" + name
	if name == "VoltaicGrenade" {
		id = "Metadata/Items/Gems/SkillGemVoltaicGrenade"
	}
	w.Gems = append(w.Gems, gem{ID: id})
	m.Level = 90
	m.Groups[0].Gems[0] = build.Gem{ID: id, Level: 10, Enabled: true}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "10"}, "hitChance": {Value: "100"}, "enemyArmour": {Value: "0"}}
	return w, m
}

func TestGasGrenadeCloud(t *testing.T) {
	w, m := grenadeCase(t, "GasGrenade")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"SkillEffectSeconds": 6, "Group1GasClouds": 6, "Group1GasPeakRadius": 3.6,
		"Group1GasExplosions": 0, "GasGrenadeCloudPct": 337, "GasExplosionAttackPct": 370,
	})
	if r.Stats["FullAilmentDPS"] <= 0 {
		t.Fatal(r.Issues)
	}
	assertDamageBins(t, r.CombatLog)
	m.Groups = append(m.Groups, boltGroup(explosiveID))
	// При 15% качества до конца боя успевает появиться ещё одно облако.
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1GasClouds": 3, "Group1GasExplosions": 2})
	assertDamageBins(t, r.CombatLog)
	m.Groups[1].Gems[0].Quality = 0
	r = modelResult(t, w, m)
	if r.Stats["Group1GasClouds"] == 0 || r.Stats["Group1GasExplosions"] != r.Stats["Group1GasClouds"] {
		t.Fatal(r.Stats["Group1GasExplosions"], r.Stats["Group1GasClouds"], r.Issues)
	}
	assertDamageBins(t, r.CombatLog)
}

func TestVoltaicGrenade(t *testing.T) {
	w, m := grenadeCase(t, "VoltaicGrenade")
	m.Config["electrocutionThreshold"] = build.ConfigValue{Value: "1"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ElectrocuteMultiplier": 3.4, "VoltaicDurationMS": 6000})
	if r.Stats["VoltaicSeconds"] <= 0 || r.Stats["Electrocutions"] == 0 {
		t.Fatal(r.Issues)
	}
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	miss := modelResult(t, w, m)
	if miss.Stats["VoltaicSeconds"] != 0 || miss.Stats["Electrocutions"] != 0 {
		t.Fatal("Промах наложил эффект гранаты")
	}
}

func TestVoltaicOtherLightningHits(t *testing.T) {
	var f fight
	f.hazards.electric.threshold = 100
	f.hazards.voltaic.start(1, 10, 6000, 1)
	d := native.SkillDamage{Stats: map[string]float64{"LightningAverage": 20}}
	g := &damageGroup{}
	f.now = 2
	f.electricHit(g, d, 0, 1)
	f.now = 6
	d.Mods.Add("CannotElectrocute", modifier.Base, 1, "test")
	f.electricHit(g, d, 0, 1)
	f.now = 7
	d.Mods = nil
	f.electricHit(g, d, 0, 1)
	if f.hazards.electric.amount != 20 {
		t.Fatal(f.hazards.electric)
	}
}

func TestClusterGrenadeCombined(t *testing.T) {
	w, m := grenadeCase(t, "ClusterGrenade")
	base := modelResult(t, w, m)
	m.Config["clusterGrenadeHits"] = build.ConfigValue{Value: "3"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1GrenadeExplosions": 1, "ClusterMiniCount": 18,
		"Group1ClusterGrenadeMiniPlayerStrikes": 3, "Group1ClusterGrenadeMiniPlayerFirstHitSeconds": 5 + 1/1.2,
		"RotationManaSpent": base.Stats["RotationManaSpent"]})
	assertDamageBins(t, r.CombatLog)
	m.Groups[0].Gems[0].StatSet = 2
	single := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FullHitDPS": base.Stats["FullHitDPS"] + 3*single.Stats["FullHitDPS"]})
	m.Groups[0].Gems[0].StatSet = 1
	m.Config["consumedHeat"] = build.ConfigValue{Value: "true"}
	hot := modelResult(t, w, m)
	if hot.Stats["FullHitDPS"] <= r.Stats["FullHitDPS"] || hot.Stats["ClusterHeatConsumed"] != 5 {
		t.Fatal(hot.Issues)
	}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "5"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1ClusterGrenadeMiniPlayerStrikes": 0})
}
