package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"testing"
)

func TestCatalogReport(t *testing.T) {
	r, err := CatalogReport()
	if err != nil || r.VerifiedInGame || r.Tree.Main.Total != 4201 || r.Tree.Ascendancies.Total != 480 ||
		r.Tree.Main.Recognized < 2182 || r.Traps.Main.Recognized < 2286 {
		t.Fatal(r, err)
	}
	for _, tree := range []native.TreeCoverage{r.Tree, r.Traps, r.Daggers} {
		for _, c := range []native.PassiveCoverage{tree.Main, tree.Ascendancies, tree.Classes, tree.Branches} {
			if c.Total != c.Recognized+c.Partial+c.Unknown || c.Unknown+c.Partial > c.UnparsedLines {
				t.Fatal(c)
			}
		}
	}
}

func TestAttackScopeAndFreezing(t *testing.T) {
	for _, linked := range []bool{false, true} {
		r, err := native.AllocatedWithConditions("Ranger", 0, []int{1151, 1170, 10474}, nil, nil, native.Conditions{"linkedHazard": linked})
		if err != nil || len(r.Issues) > 0 {
			t.Fatal(r, err)
		}
		if r.Modifiers.Resolve("AttackArea", nil).Increased != 6 {
			t.Fatal(r.Modifiers)
		}
		d := native.SkillDamage{Stats: map[string]float64{"ColdAverage": 100}, Mods: r.Modifiers}
		for _, v := range []float64{0, 1.15} {
			if v != 0 {
				d.Stats["FreezeMultiplier"] = v
			}
			f := frostMeter{threshold: 1000}
			f.hit(d, 1, 10)
			if f.amount < 114.999999 || f.amount > 115.000001 {
				t.Fatal(f.amount)
			}
		}
		checkArea(t, r.Modifiers)
	}
}

func checkArea(t *testing.T, mods modifier.List) {
	for _, key := range []string{"DamageMin", "DamageMax", "Seconds"} {
		mods.Add(key, modifier.Base, 1, "test")
	}
	for _, want := range []float64{1, 1.1} {
		v, err := native.Estimate("melee", "physical", mods)
		if err != nil || v.Average != want {
			t.Fatal(v, err)
		}
		mods.Add("AreaHit", modifier.Base, 1, "test")
	}
	if !isAreaHit("Metadata/Items/Gems/SkillGemSunder", "SunderPlayer") || isAreaHit("Metadata/Items/Gems/SkillGemLightningArrow", "LightningArrowPlayer") {
		t.Fatal("Неверная область удара")
	}
}

func TestFlaskRecoveryModifiers(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	for _, prefix := range []string{"LifeFlask", "ManaFlask"} {
		r.Modifiers.Add(prefix+"Amount", modifier.Base, 200, "item")
		r.Modifiers.Add(prefix+"Seconds", modifier.Base, 4, "item")
	}
	for _, line := range []string{"10% increased Life and Mana Recovery from Flasks", "5% increased Life Recovery from Flasks", "20% increased Flask Charges gained", "Life Flasks gain 2 charges per Second"} {
		r.Modifiers = append(r.Modifiers, modifier.Additional(line, "tree")...)
	}
	reportFlasks(&r)
	if r.Stats["LifeFlaskAmount"] != 230 || r.Stats["ManaFlaskPerSecond"] != 55 || r.Stats["LifeFlaskChargesPerSecond"] != 2.4 {
		t.Fatal(r.Stats)
	}
}
