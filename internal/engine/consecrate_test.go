package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestConsecrateRecoveryRequiresStandingOnStaffGround(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Sanctified Staff", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/Staves/FourStaff12",
	}})
	const id = "Metadata/items/Gems/SkillGemStaffConsecrate"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Items[0].Raw = "Sanctified Staff"

	outside := modelResult(t, w, m)
	checkValues(t, outside, map[string]float64{
		"ConsecrateRadiusMetres": 2.2, "ConsecrateDurationSeconds": 8, "ConsecrateEffectPct": 18,
	})
	m.Config["onConsecratedGround"] = build.ConfigValue{Value: "true"}
	onGround := modelResult(t, w, m)
	checkValues(t, onGround, map[string]float64{
		"ConsecrateLifeRegenPct": 5.9, "ConsecrateCurseReductionPct": 59,
		"LifeRegenPerSecond": outside.Stats["LifeRegenPerSecond"] + onGround.Stats["Life"]*.059,
	})
	if onGround.Modifiers.Resolve("CurseEffectOnSelf", nil).Increased != -59 || onGround.Stats["FullDPS"] > 0 {
		t.Fatal("Не учтено ослабление проклятий или появилось попадание")
	}
	m.Groups[0].Gems[0].Level, m.Groups[0].Gems[0].Quality = 20, 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"ConsecrateEffectPct": 38, "ConsecrateLifeRegenPct": 6.9, "ConsecrateCurseReductionPct": 69,
		"ConsecrateCastSeconds": 1.25 / 1.1,
	})
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if r.Stats["ConsecrateLifeRegenPct"] > 0 || math.Abs(r.Stats["LifeRegenPerSecond"]-outside.Stats["LifeRegenPerSecond"]) > 1e-8 {
		t.Fatal("Обычная булава даровала освящённую землю")
	}
}
