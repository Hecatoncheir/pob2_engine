package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestOilBarrageProjectileModes(t *testing.T) {
	w, m := formBuild(t, "OilBarrage", 10, 20)
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 172, "AverageDamage": 18, "OilBarrageProjectiles": 3,
		"OilBarrageExposurePct": 35, "OilBarrageDuration": 6,
		"BaseManaCost": 17, "ChannelBaseManaPerMinute": 1037,
	})
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Период полной очереди пока неизвестен")
	}
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].StatSet = 2
	m.Config["powerCharges"] = build.ConfigValue{Value: "1"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 312, "PhysicalAverage": 19.5, "LightningAverage": 13,
		"ConversionPct": 40, "OilBarrageChargeInterval": 1.5,
		"BaseManaCost": 41, "ChannelBaseManaPerMinute": 2430,
	})
	if _, ok := r.Stats["OilBarrageExposurePct"]; ok {
		t.Fatal("Усиленные снаряды не создают масляную землю")
	}
}

func TestOilBarrageRequiresTalismanAndPowerForEmpoweredProjectile(t *testing.T) {
	w, m := formBuild(t, "OilBarrage", 10, 0)
	m.Groups[0].Gems[0].StatSet = 2
	if _, ok := modelResult(t, w, m).Stats["AttackDamagePct"]; ok {
		t.Fatal("Для усиленной очереди нужен заряд энергии")
	}
	m.Config["powerCharges"] = build.ConfigValue{Value: "1"}
	m.Items[0].Raw = "Wooden Club"
	if _, ok := modelResult(t, w, m).Stats["AttackDamagePct"]; ok {
		t.Fatal("Булава не подходит")
	}
}
