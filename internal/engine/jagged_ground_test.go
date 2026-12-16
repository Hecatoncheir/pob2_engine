package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func groundModel(t *testing.T, ids ...string) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	m.Level = 90
	w.Items = append(w.Items, baseItem{Name: "Wrapped Quarterstaff", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/Staves/FourQuarterstaff1", Weapon: [4]int{7, 12, 714, 1000}}})
	m.Items[0].Raw = "Wrapped Quarterstaff"
	m.Config = map[string]build.ConfigValue{"hitChance": {Value: "100"}, "rotationSeconds": {Value: "10"}, "enduranceCharges": {Value: "3"}}
	id := "Metadata/Items/Gem/SkillGemVaultingImpact"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups[0].Gems[0] = build.Gem{ID: id, Level: 10, Enabled: true}
	for _, name := range ids {
		key := "Metadata/Items/Gems/SupportGem" + name
		w.Gems = append(w.Gems, gem{ID: key})
		m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: key, Level: 1, Enabled: true})
	}
	return w, m
}

func TestJaggedGroundChargedSlam(t *testing.T) {
	w, m := groundModel(t, "JaggedGround", "UnstableGround")
	r := modelResult(t, w, m)
	assertDamageBins(t, r.CombatLog)
	checkValues(t, r, map[string]float64{
		"Group1Uses": 5, "Group1JaggedSlams": 3, "Group1JaggedSlamSeconds": 8,
		"EnduranceChargesSpent": 3, "JaggedGroundPeakSlowPct": 40,
	})
	m.Config["enduranceCharges"] = build.ConfigValue{Value: "0"}
	base := modelResult(t, w, m)
	if base.Stats["JaggedGroundSeconds"] != 0 || base.Stats["FullDPS"] == 0 {
		t.Fatal(base.Stats["JaggedGroundSeconds"], base.Issues)
	}
	// Первое попадание создаёт область, следующие четыре получают усиление.
	checkValues(t, r, map[string]float64{"FullDPS": base.Stats["FullDPS"] * 1.16})
}

func TestJaggedGroundAftershocks(t *testing.T) {
	w, m := groundModel(t, "JaggedGround", "JaggedGroundTwo", "UnstableGround", "AftershockThree")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"Group1Uses": 5, "Group1Aftershocks": 5, "Group1JaggedSlams": 3, "Group1JaggedAftershocks": 5, "Group1JaggedAftershockSeconds": 4,
		"EnduranceChargesSpent": 3,
	})
	if r.Stats["UnstableGroundSeconds"] > 10 || r.Stats["JaggedMeanTakenPct"] > 20 {
		t.Fatalf("Бонус областей суммируется, среднее %v", r.Stats["JaggedMeanTakenPct"])
	}
	delete(m.Config, "enduranceCharges")
	m.Groups[0].Gems = m.Groups[0].Gems[:4]
	none := modelResult(t, w, m)
	if none.Stats["JaggedGroundSeconds"] != 0 {
		t.Fatal("Область без зарядов и толчков")
	}
}

func TestJaggedGroundOverlap(t *testing.T) {
	var j jaggedFloor
	a := &jaggedSource{slow: 40, taken: 20}
	j.place(1, 12, 8000, a)
	j.place(2, 12, 4000, a)
	j.place(6, 12, 8000, &jaggedSource{slow: 40})
	if j.bonusAt(8) != .2 || j.bonusAt(9) != 0 || j.active.uptime != 11 || j.unstable.uptime != 8 {
		t.Fatal(j)
	}
}
