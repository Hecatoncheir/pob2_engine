package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestWyvernDevourLandingAfterCorpseDash(t *testing.T) {
	w, m := formBuild(t, "WyvernDevour", 10, 0)
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["nearbyCorpses"] = build.ConfigValue{Value: "4"}
	m.Config["actionTravel"] = build.ConfigValue{Value: "2"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 128, "AverageDamage": 13.5, "DevourCorpsesPerUse": 3,
		"DevourLifePerCorpse": 116, "DevourLifePerUse": 348, "DevourPowerChargesPerUse": 3, "BaseManaCost": 23,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 235, "AverageDamage": 25, "DevourLifePerCorpse": 337,
		"DevourFlaskCharmChargeChance": 50, "BaseManaCost": 55,
	})
	if _, ok := r.Stats["FullDPS"]; ok {
		t.Fatal("Период выбора цели и рывка ещё не подтверждён")
	}
}

func TestWyvernDevourNeedsCorpseDashAndTalisman(t *testing.T) {
	w, m := formBuild(t, "WyvernDevour", 10, 0)
	m.Config["nearbyCorpses"] = build.ConfigValue{Value: "1"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"DevourCorpsesPerUse": 1})
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Поглощение без рывка не наносит урона")
	}
	m.Config["actionTravel"] = build.ConfigValue{Value: "2"}
	delete(m.Config, "nearbyCorpses")
	r = modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("В сценарии нужна цель для рывка")
	}
	m.Config["nearbyCorpses"] = build.ConfigValue{Value: "1"}
	m.Items[0].Raw = "Wooden Club"
	r = modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Булава не подходит")
	}
}
