package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestBearRampageImpactAndRage(t *testing.T) {
	w, m := formBuild(t, "BearRampage", 10, 0)
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["supportChannelSeconds"] = build.ConfigValue{Value: "3.5"}
	m.Config["useEnemyArmour"] = build.ConfigValue{Value: "false"}
	// Уровень 10: 8–13 × 164% даёт 13–21 с округлением концов.
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 164, "AverageDamage": 17, "BaseManaCost": 41,
		"ChannelMinSeconds": 3, "RampageRageFreeSeconds": 2.5,
		"ChannelBaseRagePerSecond": 4, "RampageBaseRageForHold": 4,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 327, "AverageDamage": 34.5, "BaseManaCost": 97,
		"RampageRageFreeSeconds": 3.5, "RampageBaseRageForHold": 0,
	})
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Период ударов во время полного поддержания не подтверждён")
	}
}

func TestBearRampageRequiresTalisman(t *testing.T) {
	w, m := formBuild(t, "BearRampage", 10, 0)
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Булава не подходит")
	}
}
