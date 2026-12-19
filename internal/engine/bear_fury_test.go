package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestBearFuryOfTheMountainOneImpact(t *testing.T) {
	w, m := formBuild(t, "BearFuryOfTheMountain", 10, 0)
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 101, "AverageDamage": 11, "ConversionPct": 80, "FireAverage": 8.5,
		"ChannelBaseManaPerMinute": 1279, "ChannelMinSeconds": .2,
		"FuryOfTheMountainFissureLimit": 12, "FuryOfTheMountainAftershockMultiplier": .3,
		"FuryOfTheMountainRageOnHit": 3,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 145, "AverageDamage": 15, "FireAverage": 12,
		"ChannelBaseManaPerMinute": 2997, "FuryOfTheMountainRageOnHit": 5,
	})
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Период контактов и расселины пока не рассчитаны")
	}
}

func TestBearFuryOfTheMountainRequiresTalisman(t *testing.T) {
	w, m := formBuild(t, "BearFuryOfTheMountain", 10, 0)
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Булава не подходит")
	}
}
