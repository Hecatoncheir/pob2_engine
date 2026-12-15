package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestWorkshopResistances(t *testing.T) {
	w := newSession(t)
	call(t, w, "equipItem", row{"slot": "Ring 1", "raw": "Кольцо\n+50% к сопротивлению всем стихиям (собственное)\n+15% к сопротивлениям молнии и хаосу\n+5% к максимуму сопротивлений всем стихиям"})
	call(t, w, "equipItem", row{"slot": "Weapon 1", "raw": "Wand\n+100% to Fire and Cold Resistances\n+15% to Maximum Fire Resistance"})
	call(t, w, "equipItem", row{"slot": "Weapon 1 Swap", "raw": "Wand\n-5% to all Maximum Resistances\n+80% to Chaos Resistance"})
	call(t, w, "setConfig", row{"values": row{"areaLevel": 65.0}})
	call(t, w, "setCustomMods", row{"text": "+3% to all Resistances\n-2% к максимальному сопротивлению холоду\n+12% to Fire Resistance while Ignited\nMinions have +20% to Chaos Resistance"})
	call(t, w, "loadBuild", call(t, w, "exportBuild", nil))
	r, err := w.Calculate(t.Context(), w.doc)
	if err != nil {
		t.Fatal(err)
	}
	checkValues(t, r, map[string]float64{
		"AreaLevel": 65, "FireResistTotal": 153, "FireResistPenalty": -60, "FireResistUncapped": 93,
		"FireResistMax": 90, "FireResist": 90, "FireResistOverCap": 3,
		"ColdResistMax": 78, "ColdResist": 78, "ColdResistOverCap": 15,
		"LightningResist": 8, "ChaosResist": 18, "ChaosResistMax": 75,
	})
	checkWarning(t, r, "config.customMods.3")
	checkValues(t, r, map[string]float64{"MinionChaosResist": 20})
	if !hasSource(r, "client.area.65") || !hasSource(r, "item.1.Ring 1.line.2") {
		t.Fatal(r.Modifiers)
	}
	call(t, w, "selectWeaponSet", row{"index": 2})
	checkStat(t, w, "FireResist", -7)
	checkStat(t, w, "FireResistMax", 75)
	checkStat(t, w, "ChaosResist", 70)
	checkStat(t, w, "ChaosResistOverCap", 28)
	call(t, w, "setConfig", row{"values": row{"areaLevel": nil}})
	checkStat(t, w, "FireResist", 53)
}

func TestPreviewOverCap(t *testing.T) {
	w := newSession(t)
	call(t, w, "setCustomMods", row{"text": "+75% to Fire Resistance"})
	result := call(t, w, "compareItem", row{"slot": "Ring 1", "raw": "Ring\n+12% to Fire Resistance (implicit)"})
	checkStat(t, w, "FireResistOverCap", 0)
	changes := map[string]any{}
	for _, v := range result["comparison"].(row)["rows"].([]any) {
		entry := v.(row)
		changes[entry["id"].(string)] = entry["changeText"]
	}
	if changes["FireResistOverCap"] != "+12" || changes["FireResist"] != nil {
		t.Fatal(changes)
	}
}

func TestInvalidAreaKeepsOtherStats(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"0", "-1", "12.5", "101", "NaN"} {
		m.Config["areaLevel"] = build.ConfigValue{Value: value}
		r := modelResult(t, w, m)
		checkWarning(t, r, "config.areaLevel")
		checkValues(t, r, map[string]float64{"HitDPS": 88.228})
		if _, ok := r.Stats["FireResist"]; ok {
			t.Fatal(value, r.Stats)
		}
	}
}
