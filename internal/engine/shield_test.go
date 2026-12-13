package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestShieldValuesAndSwap(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Splintered Tower Shield", Slots: []string{"Weapon 2"}, Item: clientmeta.Item{ID: "Metadata/Items/Armours/Shields/FourShieldStr1", Block: 26}})
	m.Slots["Weapon 2"] = 3
	m.Items = append(m.Items, build.Item{ID: 3})
	for _, tc := range []struct {
		extra  string
		chance float64
	}{
		{"", 26},
		{"+4% Chance to Block\n20% increased Block chance", 36},
		{"Шанс блока: 34% (увеличено)\n20% увеличение шанса блока", 34},
		{"Chance to Block: 33% (augmented)\n+4% Chance to Block", 33},
	} {
		m.Items[2].Raw = "Splintered Tower Shield\n" + tc.extra
		checkValues(t, modelResult(t, w, m), map[string]float64{"ShieldBlock": tc.chance, "BlockChance": tc.chance})
	}
	m.WeaponSet = 2
	checkValues(t, modelResult(t, w, m), map[string]float64{"BlockChance": 0})
	m.Items[1].Raw = "Wooden Club\nChance to Block: 42%"
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"BlockChance": 0})
	checkWarning(t, r, "item.2.Weapon 1 Swap.line.2")
}

func TestIncomingResistsAndShield(t *testing.T) {
	w, m := maceBuild(t)
	m.Config = map[string]build.ConfigValue{
		"customMods": {Value: "+90% to Fire Resistance\n+100 to maximum Energy Shield\n+30% to Block chance"},
		"fireHit":    {Value: "1000"}, "evadeChance": {Value: "0"},
	}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FireResist": 75, "EstimatedFireHitTaken": 250, "EstimatedAverageHitTaken": 175, "EstimatedShieldLoss": 100, "EstimatedLifeLoss": 150})
	m.Config["areaLevel"] = build.ConfigValue{Value: "100"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EstimatedFireHitTaken": 1000 - 10*r.Stats["FireResist"]})
	m.Config["fireHit"] = build.ConfigValue{Value: "-1"}
	r = modelResult(t, w, m)
	checkWarning(t, r, "config.fireHit")
	if _, ok := r.Stats["EffectiveHitPool"]; ok {
		t.Error("Получено EHP при отрицательном уроне")
	}
}
