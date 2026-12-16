package engine

import (
	"encoding/json"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"os"
	"slices"
	"testing"
)

func TestGrantedAttributes(t *testing.T) {
	var cases []struct {
		Hero     string
		Path     []int
		Expected [3]float64
	}
	data, err := os.ReadFile("../../testdata/native/attributes.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &cases); err != nil || len(cases) != 119 {
		t.Fatal(err, len(cases))
	}
	w := newSession(t)
	classIDs := map[string]int{}
	for _, class := range w.classes {
		classIDs[class.Name] = class.ID
	}
	for _, sample := range cases {
		last := len(sample.Path) - 1
		m := build.Model{Class: sample.Hero, Level: 90, WeaponSet: 1, Nodes: sample.Path[:last]}
		m.ClassID = classIDs[sample.Hero]
		before := modelResult(t, w, m)
		m.Nodes = sample.Path
		after := modelResult(t, w, m)
		for i, key := range []string{"Str", "Dex", "Int"} {
			if got := after.Stats[key] - before.Stats[key]; got != sample.Expected[i] {
				t.Errorf("%s %d %s: %g вместо %g", sample.Hero, sample.Path[last], key, got, sample.Expected[i])
			}
		}
	}
}

const (
	rapidTwo     = rapidID + "Two"
	controlledID = "Metadata/Items/Gems/SupportGemControlledDestruction"
	consideredID = "Metadata/Items/Gem/SupportGemConsideredCasting"
	martialID    = "Metadata/Items/Gems/SupportGemMartialTempo"
)

func supportModel(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w := modifierBuild(t)
	m := build.Model{Class: "Witch", Level: 90, WeaponSet: 1, MainGroup: 1,
		Groups: []build.Group{{Enabled: true, Gems: []build.Gem{{ID: frostboltID, Level: 10, Enabled: true}}}}}
	return w, m
}

func TestCastingSupportsAndPreview(t *testing.T) {
	for _, tc := range []struct {
		id              string
		dps, crit, cost float64
	}{
		{rapidID, 75.67, 12, 20}, {rapidTwo, 78.96, 12, 20}, {controlledID, 76.25, 0, 20}, {consideredID, 75.565, 12, 23},
	} {
		w, m := supportModel(t)
		before := 65.8
		v, err := w.variant(t.Context(), m, &before, tc.id, compareArmourRotation(m))
		if err != nil || v.Error != nil || v.After == nil {
			t.Fatal(tc.id, err, v.Error)
		}
		m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: tc.id, Level: 1, Enabled: true})
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{"HitDPS": tc.dps, "CritChance": tc.crit, "BaseManaCost": 20, "ManaCost": tc.cost})
		if *v.After != r.Stats["HitDPS"] {
			t.Fatal(tc.id, "разные расчёты при примерке и установке")
		}
	}
}

func TestSupportExclusions(t *testing.T) {
	w, m := supportModel(t)
	before := 65.8
	v, err := w.variant(t.Context(), m, &before, martialID, compareArmourRotation(m))
	if err != nil || v.After != nil || v.Error == nil {
		t.Fatal("поддержка атак применена к чарам")
	}
	m.Config = map[string]build.ConfigValue{"critChance": {Value: "100"}}
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: controlledID, Level: 1, Enabled: true})
	checkValues(t, modelResult(t, w, m), map[string]float64{"CritChance": 0})
	m.Groups[0].Gems[1].Enabled = false
	checkValues(t, modelResult(t, w, m), map[string]float64{"CritChance": 100})
	w.Gems = append(w.Gems, gem{ID: rapidTwo, Name: "Rapid Casting II", Support: true}, gem{ID: controlledID, Name: "Controlled Destruction", Support: true}, gem{ID: martialID, Name: "Rapid Attacks I", Support: true})
	opts, err := w.CompatibleSupports(t.Context(), w.doc, build.SkillSupportTarget{GroupID: 1, TargetIndex: 1, SupportID: rapidTwo})
	if err != nil || opts.Candidate.Compatible || !slices.Equal(opts.SupportIDs, []string{controlledID}) {
		t.Fatal(opts, err)
	}
}

func TestDamageOverTime(t *testing.T) {
	w, m := supportModel(t)
	for _, tc := range []struct {
		name           string
		value, seconds float64
	}{{"Tornado", 2763, 8}, {"Contagion", 1184, 5}, {"EssenceDrain", 5078, 4}} {
		id := "Metadata/Items/Gems/SkillGem" + tc.name
		w.Gems = []gem{{ID: id}}
		m.Groups[0].Gems[0].ID = id
		m.Config = map[string]build.ConfigValue{"increasedDamage": {Value: "50"}, "increasedSpeed": {Value: "100"}, "critChance": {Value: "100"}}
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{"DotDPS": tc.value / 60 * 1.5, "BaseDuration": tc.seconds})
		if _, ok := r.Stats["HitDPS"]; ok {
			t.Fatal("постепенный урон засчитан как попадание")
		}
	}
}

func TestWeaponConversionAndSpeed(t *testing.T) {
	w, m := maceBuild(t)
	id := "Metadata/Items/Gems/SkillGemLightningArrow"
	w.Gems = []gem{{ID: id}}
	w.Items = append(w.Items, baseItem{Name: "Crude Bow", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/Bows/FourBow1", Weapon: [4]int{6, 9, 833, 500}}})
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}, {ID: martialID, Level: 1, Enabled: true}}
	if _, ok := modelResult(t, w, m).Stats["HitDPS"]; ok {
		t.Fatal("стрела доступна с булавой")
	}
	m.Items[0].Raw = "Crude Bow"
	m.Config["customMods"] = build.ConfigValue{Value: "100% increased Physical Damage\n50% increased Lightning Damage"}
	r := modelResult(t, w, m)
	critical := 1.04
	checkValues(t, r, map[string]float64{"ConversionPct": 80, "PhysicalAverage": 5 * critical, "LightningAverage": 14 * critical, "Speed": 1.15 / .833, "HitDPS": 19 * critical * 1.15 / .833 * .8})
}

func TestShieldArmourAndWeaponSwap(t *testing.T) {
	w, m := maceBuild(t)
	const shieldSkill = "Metadata/Items/Gem/SkillGemShieldWall"
	w.Gems = []gem{{ID: shieldSkill}}
	m.Groups[0].Gems[0].ID = shieldSkill
	w.Items = append(w.Items, baseItem{Name: "Splintered Tower Shield", Slots: []string{"Weapon 2"}, Defence: [3]float64{18, 0, 0}, Item: clientmeta.Item{ID: "Metadata/Items/Armours/Shields/FourShieldStr1"}})
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Splintered Tower Shield"})
	m.Slots["Weapon 2"] = 3
	m.Config["customMods"] = build.ConfigValue{Value: "100% increased Armour"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ShieldArmour": 18, "AttackDamagePct": 128, "CritChance": 4, "HitDPS": 72 * 1.04 * .8})
	m.WeaponSet = 2
	if _, ok := modelResult(t, w, m).Stats["HitDPS"]; ok {
		t.Fatal("щит в другом наборе")
	}
}

func TestIceStrikeVariants(t *testing.T) {
	w, m := maceBuild(t)
	const ice = "Metadata/Items/Gems/SkillGemIceStrike"
	w.Gems = []gem{{ID: ice}}
	w.Items = append(w.Items, baseItem{Name: "Wrapped Quarterstaff", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/Staves/FourQuarterstaff1", Weapon: [4]int{7, 12, 714, 1000}}})
	m.Items[0].Raw = "Wrapped Quarterstaff"
	m.Groups[0].Gems[0].ID = ice
	checkValues(t, modelResult(t, w, m), map[string]float64{"AttackDamagePct": 115, "ConversionPct": 80, "Speed": 1.4 / .714})
	m.Groups[0].Gems[0].StatSet = 2
	checkValues(t, modelResult(t, w, m), map[string]float64{"AttackDamagePct": 249, "ConversionPct": 80, "Speed": .7 / .714})
}

func TestMonkMana(t *testing.T) {
	w := newSession(t)
	m := build.Model{Class: "Monk", ClassID: 10, Level: 24, WeaponSet: 1, Nodes: []int{44683, 52980, 18970, 11938, 39964, 48198}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Dex": 16, "Int": 16, "Mana": 158})
	m.Nodes = m.Nodes[:5]
	checkValues(t, modelResult(t, w, m), map[string]float64{"Dex": 11, "Int": 11, "Mana": 148})
}

func TestUnknownSupportIsNotAnIncompatibleType(t *testing.T) {
	w, _ := supportModel(t)
	w.Gems = []gem{{ID: "missing", Name: "Unknown", Levels: []int{1}, Support: true}, {ID: "hidden", Name: "[DNT] Test", Levels: []int{1}, Support: true}}
	entries := w.gemEntries("supports")
	if len(entries) != 1 || entries[0]["supportRuleKnown"] != false {
		t.Fatal(entries)
	}
	result, err := w.CompatibleSupports(t.Context(), w.doc, build.SkillSupportTarget{GroupID: 1, TargetIndex: 1, SupportID: "missing"})
	if err != nil || result.Candidate.ReasonCode != "UNKNOWN_RULE" || result.Candidate.Compatible {
		t.Fatal(result, err)
	}
}
