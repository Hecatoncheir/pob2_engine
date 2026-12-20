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

func TestThrownHandAndRecall(t *testing.T) {
	w, m := maceBuild(t)
	w.Gems = append(w.Gems, gem{ID: brinerotID})
	b := boltGroup(brinerotID)
	b.Gems[0] = build.Gem{ID: brinerotID, Level: 10, Enabled: true}
	m.Groups = append([]build.Group{b}, m.Groups...)
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "4"}, "objectProjectileRate": {Value: "2"}}
	held := modelResult(t, w, m)
	if held.Stats["Group2Uses"] != 0 || held.Stats["ThrownWeaponSeconds"] <= 0 {
		t.Fatal("Удар без оружия", held.Stats["Group2Uses"])
	}
	m.Config["objectRecallSeconds"] = build.ConfigValue{Value: "1"}
	recall := modelResult(t, w, m)
	checkValues(t, recall, map[string]float64{"ThrownRecalls": 1, "ThrownWeaponSeconds": 1, "BrinerotDurabilityUsed": 1})
	if recall.Stats["Group2Uses"] <= 0 {
		t.Fatal("После отзыва недоступна атака", recall.Issues)
	}
	m.Groups = m.Groups[:1]
	m.Slots["Weapon 2"] = 2
	m.Config["throwOffHand"] = build.ConfigValue{Value: "true"}
	left := modelResult(t, w, m)
	if left.Stats["ObjectHand"] != 2 || left.Stats["WeaponPhysicalMax"] <= held.Stats["WeaponPhysicalMax"] {
		t.Fatal("Не учтена левая рука", left.Stats["ObjectHand"], left.Stats["WeaponPhysicalMax"], held.Stats["WeaponPhysicalMax"], left.Issues)
	}
}

func TestConduitDistinctTargets(t *testing.T) {
	w, m := maceBuild(t)
	w.Gems = []gem{{ID: brinerotID}}
	m.Groups[0].Gems = []build.Gem{{ID: brinerotID, Level: 10, Enabled: true}}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "2"}, "objectProjectileRate": {Value: "1"}}
	one := modelResult(t, w, m)
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "100"}
	many := modelResult(t, w, m)
	checkValues(t, many, map[string]float64{
		"FullDPS": one.Stats["FullDPS"], "ConduitOtherDirectHits": 4, "ConduitChainHits": 25,
		"ConduitOtherHitDPS": 29 * one.Stats["FullHitDPS"],
	})
}

func TestMutewindCopyAndQuality(t *testing.T) {
	const id = "Metadata/Items/Gems/SkillGemTempestOfTheMutewind"
	w, m := arrowModel(t, "PoisonBurstArrow")
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups = append([]build.Group{{Enabled: true, Gems: []build.Gem{{ID: id, Level: 10, Enabled: true}}}}, m.Groups...)
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "4"}, "objectProjectileRate": {Value: "1"}}
	auto := modelResult(t, w, m)
	checkValues(t, auto, map[string]float64{"MutewindCopySourceGroup": 2, "Group1MutewindProjectileCopyTriggers": 3})
	m.Config["objectProjectileGroup"] = build.ConfigValue{Value: "3"}
	absent := modelResult(t, w, m)
	if absent.Stats["Group1MutewindProjectileCopyTriggers"] != 0 {
		t.Fatal("Ошибочный номер группы не должен переключать поиск на другую группу")
	}
	m.Config["objectProjectileGroup"] = build.ConfigValue{Value: "2"}
	copy := modelResult(t, w, m)
	checkValues(t, copy, map[string]float64{"FullDPS": auto.Stats["FullDPS"]})
	m.Groups[0].Gems[0].Quality = 20
	quality := modelResult(t, w, m)
	checkValues(t, quality, map[string]float64{"Group1MutewindProjectileCopyTriggers": 3, "Group1MutewindTempestSnowballPlayerTriggers": 3, "Group2Uses": 0, "MutewindQualityColdPct": 10})
	if copy.Stats["FullDPS"] <= absent.Stats["FullDPS"] || quality.Stats["FullDPS"] <= copy.Stats["FullDPS"] {
		t.Fatal(absent.Stats["FullDPS"], copy.Stats["FullDPS"], quality.Stats["FullDPS"])
	}
}
