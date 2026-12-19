package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestQuarterstaffParryComesFromActiveGuard(t *testing.T) {
	w, m := guardBuild(t, "Metadata/Items/Gem/SkillGemParryQuarterstaff")
	w.Items = append(w.Items, baseItem{Name: "Long Quarterstaff", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/Staves/FourQuarterstaff2", Weapon: [4]int{100, 100, 1000, 500},
	}})
	m.Items[0].Raw = "Long Quarterstaff"
	delete(m.Slots, "Weapon 2")
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 77, "GuardHitAverage": 77, "GuardRetaliations": 4,
		"GuardRangeMetres": 1, "StunBuildupPct": 500, "ParriedDuration": 2,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Config["enemyDistance"] = build.ConfigValue{Value: "1.2"}
	if modelResult(t, w, m).Stats["GuardRetaliations"] > 0 {
		t.Fatal("Удар ближнего боя парирован за пределами области")
	}
	m.Config["guardProjectile"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 125, "GuardHitAverage": 125, "GuardRetaliations": 4, "GuardRangeMetres": 1.5,
	})
	m.Items[0].Raw = "Wooden Club"
	if modelResult(t, w, m).Stats["GuardRetaliations"] > 0 {
		t.Fatal("Одноручная булава прошла проверку боевого посоха")
	}
}
