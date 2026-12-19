package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestWyvernFlameBreathOneHitAndRage(t *testing.T) {
	w, m := formBuild(t, "WyvernFlameBreath", 10, 0)
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["supportChannelSeconds"] = build.ConfigValue{Value: "6"}
	m.Config["customMods"] = build.ConfigValue{Value: "100% increased Melee Damage\n100% increased Projectile Damage"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 59, "AverageDamage": 6.5, "FireAverage": 6.5, "ConversionPct": 100,
		"BaseManaCost": 67, "BaseCooldown": 6, "ChannelMinSeconds": 3,
		"ChannelBaseRagePerSecond": 6, "FlameBreathRageFreeSeconds": 4, "FlameBreathBaseRageForHold": 12,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	m.Config["powerCharges"] = build.ConfigValue{Value: "1"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 109, "AverageDamage": 17, "LightningAverage": 5.5, "ExtraLightningPct": 50,
		"BaseManaCost": 157, "FlameBreathRagePerSecond": 3,
		"FlameBreathRageFreeSeconds": 5, "FlameBreathBaseRageForHold": 3,
	})
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Период контактов дыхания пока не определён")
	}
}

func TestWyvernFlameBreathRequiresTalisman(t *testing.T) {
	w, m := formBuild(t, "WyvernFlameBreath", 10, 0)
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Булава не подходит")
	}
}
