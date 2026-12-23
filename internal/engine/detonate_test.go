package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestDetonateQueue(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap", "Detonate")
	m.Config["trapDetonate"] = build.ConfigValue{Value: "true"}
	m.Config["trapStealth"] = build.ConfigValue{Value: "true"}
	m.Config["initialDarkness"] = build.ConfigValue{Value: "10"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 2, "Group2Uses": 2, "DetonateUses": 2, "DetonatedTraps": 2, "DetonateAmbushes": 1, "DetonateDarkness": 10, "FullHitDPS": 77})
	m.Groups[1].Gems[0].Level = 20
	m.Groups[1].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1DetonatedAreaPct": 40})
	m.Groups[1].ExcludeFromDPS = true
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Uses": 3, "FullHitDPS": 105})
}

func TestDetonateRange(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap", "Detonate")
	m.Config["detonateDistance"] = build.ConfigValue{Value: "5.5"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"DetonateRadiusMetres": 5.5, "DetonatedTraps": 2})
	m.Config["detonateDistance"] = build.ConfigValue{Value: "5.51"}
	r = modelResult(t, w, m)
	if r.Stats["DetonatedTraps"] != 0 || r.Stats["DetonateUses"] != 0 || r.Stats["TrapsWaiting"] <= 0 {
		t.Fatal("Подрыв за пределами радиуса")
	}
}

func TestDetonateAlone(t *testing.T) {
	w, m := trapModel(t, "Detonate")
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"DetonateSeconds": 0.5, "DetonateAreaMorePct": 40, "DetonateDamageMorePct": 0})
	if r.Stats["DetonateUses"] != 0 || r.Stats["FullDPS"] != 0 {
		t.Fatal("Подрыв без ловушек нанёс урон")
	}
}
