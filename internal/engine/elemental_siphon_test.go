package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func elementalSiphonBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := spearfieldBuild(t)
	skill := rotationGem("SkillGemElementalSiphon", 10)
	skill.ID = "Metadata/Items/Gem/SkillGemElementalSiphon"
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	return w, m
}

func TestElementalSiphonStrike(t *testing.T) {
	w, m := elementalSiphonBuild(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 267, "Group1Strikes": 1, "FullDPS": 18.5 / 1.5})
	m.Groups[0].Gems[0].Level = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"AttackDamagePct": 531, "Group1Strikes": 1, "FullDPS": 37.5 / 1.5})
	m.Items[0].Raw = "Wooden Club"
	r = modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 {
		t.Fatal("Одноручная булава не подходит")
	}
}

func TestElementalSiphonCooldown(t *testing.T) {
	w, m := elementalSiphonBuild(t)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3.2"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 2, "SiphonResistCooldownResets": 2})
	m.Config["enemyColdResist"] = build.ConfigValue{Value: "40"}
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "20"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 1, "SiphonColdResistanceRemoved": 1})
	m.Config["enemyFireResist"] = build.ConfigValue{Value: "40"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 1, "SiphonAmbiguousResistance": 1})
}

func TestElementalSiphonResistanceWindow(t *testing.T) {
	d := native.SkillDamage{Target: native.Target{Resist: map[string]float64{"Fire": 30, "Cold": 40, "Lightning": -20}}}
	v := siphonResistance{"Cold": 9}
	active, changed := v.apply(d, 8.999)
	if !changed || active.Target.Resist["Cold"] != 0 || active.Target.Resist["Fire"] != 30 || active.Target.Resist["Lightning"] != -20 {
		t.Fatal(active.Target.Resist)
	}
	expired, changed := v.apply(d, 9)
	if changed || expired.Target.Resist["Cold"] != 40 {
		t.Fatal(expired.Target.Resist)
	}
}

func TestElementalSiphonFirstHitUsesOriginalResistance(t *testing.T) {
	w, m := elementalSiphonBuild(t)
	m.Config["enemyColdResist"] = build.ConfigValue{Value: "40"}
	m.Items[0].Raw += "\nAdds 10 to 10 Cold Damage"
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"SiphonColdResistanceRemoved": 1,
		"FullDPS":                     (18.5 + 27*0.6) / 1.5,
	})
}
