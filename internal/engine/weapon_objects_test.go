package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"testing"
)

func TestWeaponObjectContacts(t *testing.T) {
	for _, tc := range []struct {
		id, input, metric string
		max               float64
	}{
		{"Metadata/Items/Gem/SkillGemAscendancyRedbladeForge", "objectStrikeRate", "RedbladeForgeFlarePlayer", 6},
		{"Metadata/Items/Gem/SkillGemAscendancyRedbladeForge", "slamEventRate", "RedbladeForgeEruptionPlayer", 6},
		{brinerotID, "objectStrikeRate", "BrinerotLivingLightningZapPlayer", 30},
		{brinerotID, "objectProjectileRate", "BrinerotArcingLightningPlayer", 10},
		{"Metadata/Items/Gems/SkillGemTempestOfTheMutewind", "objectProjectileRate", "MutewindTempestSnowballPlayer", 10},
		{"Metadata/Items/Gems/SkillGemTempestOfTheMutewind", "slamEventRate", "MutewindTempestSnowballPlayer", 5},
	} {
		t.Run(tc.metric, func(t *testing.T) {
			w, m := maceBuild(t)
			w.Gems = []gem{{ID: tc.id}}
			m.Groups[0].Gems = []build.Gem{{ID: tc.id, Level: 10, Enabled: true}}
			m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "5.5"}, "hitChance": {Value: "100"}}
			if v := modelResult(t, w, m).Stats["FullDPS"]; v != 0 {
				t.Fatal("Нет источника", v)
			}
			m.Config[tc.input] = build.ConfigValue{Value: "10"}
			r := modelResult(t, w, m)
			checkValues(t, r, map[string]float64{"Group1" + tc.metric + "Triggers": tc.max})
			if r.Stats["FullHitDPS"] <= 0 {
				t.Fatal(r.Stats["Group1Uses"], r.Stats["HitChance"], r.Issues)
			}
		})
	}
}
func TestRideSpendsGlory(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gem/SkillGemMountedCharge"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "6"}, "initialGlory": {Value: "99"}, "hitChance": {Value: "100"}}
	if v := modelResult(t, w, m).Stats["FullHitDPS"]; v > 0 {
		t.Fatal("Без славы", v)
	}
	m.Config["initialGlory"] = build.ConfigValue{Value: "100"}
	plain := modelResult(t, w, m)
	m.Config["mountedObstacle"] = build.ConfigValue{Value: "true"}
	crash := modelResult(t, w, m)
	checkValues(t, crash, map[string]float64{"MountedBannersPlaced": 1, "Group1MountedChargeExplosionPlayerTriggers": 1, "Group1Uses": 1})
	if a, b := plain.Stats["FullHitDPS"], crash.Stats["FullHitDPS"]; a <= 0 || b <= a {
		t.Fatal(a, b, crash.Issues)
	}
}
