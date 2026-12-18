package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func landingModel(t *testing.T, name string, config map[string]string) calculation.Result {
	t.Helper()
	w, m := groundModel(t)
	switch name {
	case "ShockingRift", "FlamePillar", "TrickstersShard", "MorrigansInsight":
		w, m = rotationModel(t)
		m.Groups[0].Gems = []build.Gem{rotationGem("SkillGemFireball", 10)}
		m.Config = map[string]build.ConfigValue{}
	}
	for k, v := range config {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	id := "Metadata/Items/Gem/SupportGem" + name
	w.Gems = append(w.Gems, gem{ID: id, Support: true})
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: id, Level: 1, Enabled: true})
	return modelResult(t, w, m)
}

func TestGemCascadeUsesCorpsesOnce(t *testing.T) {
	r := landingModel(t, "XibaquasRending", map[string]string{"nearbyCorpses": "4", "corpseLife": "1000"})
	checkValues(t, r, map[string]float64{"ReclamationCorpses": 4, "Group1TriggeredXibaquasRendingPlayerStrikes": 4, "Group1TriggeredXibaquasRendingPlayerTriggers": 1})
	if r.Stats["Group1Uses"] < 2 || r.Stats["FullDPS"] <= landingModel(t, "XibaquasRending", nil).Stats["FullDPS"] {
		t.Fatal("Не учтены взрывы")
	}
}

func TestGemCascadeArmAndExpire(t *testing.T) {
	for _, delay := range []string{"0.39", "0.4", "8"} {
		r := landingModel(t, "Brambleslam", map[string]string{"hazardsCrossed": "8", "hazardDelay": delay})
		hits := r.Stats["Group1TriggeredBrambleslamPlayerStrikes"]
		if (delay == "0.4") != (hits > 0) || hits > 3*r.Stats["Group1Uses"] {
			t.Errorf("%s · %v", delay, hits)
		}
	}
}

func TestGemCascadeRift(t *testing.T) {
	v := func(a, b string) calculation.Result {
		return landingModel(t, "ShockingRift", map[string]string{"shockedForRift": a, "electrocutedForRift": b})
	}
	shock, electric, few := v("3", "0"), v("0", "3"), v("1", "1")
	key := "Group1TriggeredShockingRiftPlayer"
	checkValues(t, shock, map[string]float64{"RiftShocksConsumed": 3, key + "Strikes": 5, key + "Triggers": 1})
	checkValues(t, electric, map[string]float64{"RiftElectrocutionsConsumed": 3, key + "Strikes": 5, key + "Triggers": 1})
	if few.Stats[key+"Strikes"] != 0 || shock.Stats[key+"FirstHitSeconds"] >= electric.Stats[key+"FirstHitSeconds"] || few.Stats["FullDPS"] >= shock.Stats["FullDPS"] {
		t.Fatal("Порог или скорость разлома")
	}
}

func TestGemCascadePillar(t *testing.T) {
	r := landingModel(t, "FlamePillar", map[string]string{"enemyIgnited": "true", "enemyIgniteDPS": "200", "igniteRemainingSeconds": "5"})
	key := "Group1TriggeredFlamePillarPlayer"
	checkValues(t, r, map[string]float64{key + "Strikes": 1, "PillarIgniteConsumed": 200 * (5 + 1.5 - r.Stats[key+"FirstHitSeconds"])})
	if landingModel(t, "FlamePillar", nil).Stats[key+"Strikes"] != 0 {
		t.Fatal("Повторный поджог от самой поддержки")
	}
}

func TestGemCascadeFreezeAndMimics(t *testing.T) {
	base := landingModel(t, "MorrigansInsight", nil)
	frozen := landingModel(t, "MorrigansInsight", map[string]string{"enemyFrozen": "true"})
	checkValues(t, frozen, map[string]float64{"MorriganGuardGranted": 122})
	if base.Stats["MorriganGuardGranted"] > 0 || base.Stats["FullDPS"] >= frozen.Stats["FullDPS"] {
		t.Fatal("Поглощение заморозки")
	}
	r := landingModel(t, "TrickstersShard", nil)
	n := int(r.Stats["Group1Uses"])
	if n < 4 {
		t.Fatal(n)
	}
	checkValues(t, r, map[string]float64{"Group1TriggeredFracturedSelfPlayerStrikes": float64(n / 4 * 4), "FracturedMimicsCreated": float64(n)})
}

func TestWeaponSequenceConsumesShockOnce(t *testing.T) {
	w, m := groundModel(t)
	id := "Metadata/Items/Gem/SkillGemSiphoningStrike"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups[0].Gems[0].ID = id
	base := modelResult(t, w, m)
	m.Config["enemyShocked"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SiphonedShocks": 1})
	if base.Stats["SiphonedShocks"] > 0 || r.Stats["Group1Uses"] < 2 {
		t.Fatal("Начальный шок должен использоваться однократно")
	}
}

func TestWeaponSequenceSpearTips(t *testing.T) {
	w, m := groundModel(t)
	w.Items[0] = baseItem{Name: "Hardwood Spear", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSpears/FourSpear1", Weapon: [4]int{5, 9, 625, 500}}}
	m.Items[0].Raw = "Hardwood Spear"
	id := "Metadata/Items/Gems/SkillGemRapidAssault"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups[0].Gems[0].ID = id
	r := modelResult(t, w, m)
	n := r.Stats["Group1Uses"]
	if n < 2 || r.Stats["RapidAssaultDetonations"] != 0 {
		t.Fatal(n)
	}
	checkValues(t, r, map[string]float64{"RapidAssaultTips": n, "AttackAttempts": n * 5, "Group1Followups": n})
}
