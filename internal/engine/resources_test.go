package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"testing"
)

const herald = "Metadata/Items/Gems/SkillGemHeraldOfAsh"
const clarity = "Metadata/Items/Gems/SupportGemClarity"

func TestResourceEquipmentAndConditions(t *testing.T) {
	w := newSession(t)
	call(t, w, "equipItem", row{"slot": "Ring 1", "raw": "Кольцо\n+50 к максимуму здоровья\n+10 к максимуму маны\n+12 к духу\n+5 ко всем характеристикам"})
	call(t, w, "equipItem", row{"slot": "Weapon 1", "raw": "Гремящий скипетр\n20% увеличение духа"})
	call(t, w, "equipItem", row{"slot": "Weapon 1 Swap", "raw": "Rattling Sceptre\nSpirit: 140 (augmented)\n40% increased Spirit"})
	call(t, w, "setConfig", row{"values": row{"campaignSpirit": 30.0, "manaReserved": 12.0, "lifeReserved": 10.0, "spiritReserved": 14.0}})
	call(t, w, "setCustomMods", row{"text": "10% increased maximum life\n20% увеличение максимума маны"})
	saved := call(t, w, "exportBuild", nil)
	call(t, w, "loadBuild", saved)
	r, err := w.Calculate(t.Context(), w.doc)
	if err != nil {
		t.Fatal(err)
	}
	checkValues(t, r, map[string]float64{"Life": 407, "Mana": 182, "Spirit": 162, "LifeReserved": 10, "LifeUnreserved": 397, "ManaUnreserved": 170, "SpiritUnreserved": 148, "SpiritBonus": 132})
	call(t, w, "selectWeaponSet", row{"index": 2})
	checkStat(t, w, "Spirit", 182)
}

func TestAllEnabledGroupsReserveOnce(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{
		{ID: herald, Level: 10, Enabled: true}, {ID: clarity, Level: 1, Enabled: true},
	}})
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "30"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Spirit": 30, "SpiritReserved": 40, "SpiritUnreserved": 0, "SpiritReservationDeficit": 10, "HitDPS": 88.261488})
	checkWarning(t, r, "resources")
	if !hasSource(r, "gem.2.1."+herald) || !hasSource(r, "gem.2.2."+clarity) {
		t.Fatal(r.Modifiers)
	}
	m.Groups[1].Gems[1].Enabled = false
	checkValues(t, modelResult(t, w, m), map[string]float64{"SpiritReserved": 30, "SpiritReservationDeficit": 0})
	m.Groups[1].Gems[1].Enabled = true
	m.Groups[1].Gems[0].Enabled = false
	checkValues(t, modelResult(t, w, m), map[string]float64{"SpiritReserved": 0, "SpiritUnreserved": 30})
	m.Groups[1].Enabled = false
	m.Groups[1].Gems[0].Enabled = true
	checkValues(t, modelResult(t, w, m), map[string]float64{"SpiritReserved": 0, "SpiritUnreserved": 30})
}

func TestInvalidReservationDoesNotDisableHit(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	m.Config["manaReserved"] = build.ConfigValue{Value: "-20"}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "1.25"}
	r := modelResult(t, w, m)
	checkWarning(t, r, "config.manaReserved")
	checkWarning(t, r, "config.campaignSpirit")
	checkValues(t, r, map[string]float64{"HitDPS": 88.261488, "ManaReserved": 0, "Spirit": 0})
}

func TestSpecialReservations(t *testing.T) {
	w := newSession(t)
	const prefix = "Metadata/Items/Gems/SkillGem"
	const communion = "Metadata/Items/Gem/SupportGemAtzirisCommunion"
	for _, tc := range []struct {
		main, second string
		spirit, life float64
	}{
		{prefix + "Blasphemy", prefix + "Flammability", 60, 0},
		{prefix + "EnduringLegacyReservation", "Metadata/Items/Gem/SkillGemWarBanner", 60, 0},
		{herald, communion, 0, 62},
		{prefix + "SkeletalArsonist", communion, 90, 0},
	} {
		group := build.Group{Enabled: true, Gems: []build.Gem{{ID: tc.main, Enabled: true, Level: 1}, {ID: tc.second, Enabled: true, Level: 1}}}
		m := build.Model{Class: "Warrior", Level: 22, Groups: []build.Group{group}}
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{"SpiritReserved": tc.spirit, "LifeReserved": tc.life, "Life": 310, "LifeUnreserved": 310 - tc.life})
		if tc.main == prefix+"SkeletalArsonist" {
			checkWarning(t, r, "gem.1.2."+communion)
		}
	}
}

func TestScopedReservationEfficiency(t *testing.T) {
	r := calculation.Result{}
	r.Modifiers.Add("SpiritEfficiency.Herald", modifier.Increase, 20, "tree")
	reserveGroup(&r, 1, []build.Gem{{ID: herald, Enabled: true, Level: 1}})
	reserveGroup(&r, 2, []build.Gem{{ID: "Metadata/Items/Gems/SkillGemArcticArmour", Enabled: true, Level: 1}})
	if got := r.Modifiers.Resolve("SpiritReserved", nil).Base; got != 55 {
		t.Fatal(got, r.Modifiers)
	}
}
