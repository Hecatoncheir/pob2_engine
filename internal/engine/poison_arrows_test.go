package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func arrowModel(t *testing.T, skills ...string) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Crude Bow", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/Bows/FourBow1", Weapon: [4]int{6, 9, 800, 500}}})
	m.Items[0].Raw = "Crude Bow"
	m.Config = map[string]build.ConfigValue{"hitChance": {Value: "100"}, "rotationSeconds": {Value: "10"}}
	m.Groups = nil
	for _, skill := range skills {
		id := "Metadata/Items/Gem/SkillGem" + skill
		w.Gems = append(w.Gems, gem{ID: id})
		g := boltGroup(id)
		g.Gems[0].Level = 10
		g.Gems[0].Quality = 0
		m.Groups = append(m.Groups, g)
	}
	return w, m
}

func TestGasArrowDetonator(t *testing.T) {
	w, m := arrowModel(t, "GasArrow", "DetonatingArrow")
	m.Config["supportChannelSeconds"] = build.ConfigValue{Value: "0.5"}
	early := modelResult(t, w, m)
	if early.Stats["Group2Uses"] == 0 || early.Stats["Group1GasClouds"] == 0 || early.Stats["Group1GasExplosions"] != 0 {
		t.Fatal("Преждевременный взрыв или нет применений", early.Issues)
	}
	m.Config["supportChannelSeconds"] = build.ConfigValue{Value: "2"}
	full := modelResult(t, w, m)
	s := full.Stats
	if s["Group1GasArrowGasExplosionPlayerDPS"] <= 0 || s["Group1GasExplosions"] == 0 || s["Group1GasExplosions"] > s["Group1GasClouds"] {
		t.Fatal(s["Group1GasClouds"], s["Group1GasExplosions"], full.Issues)
	}
	assertDamageBins(t, full.CombatLog)
}

func TestDetonatingArrowStages(t *testing.T) {
	w, m := arrowModel(t, "DetonatingArrow")
	m.Config["supportChannelSeconds"] = build.ConfigValue{Value: "0.5"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"DetonatingGainFire": 120, "DetonatingStages": 1, "ManaCost": 7})
	m.Config["supportChannelSeconds"] = build.ConfigValue{Value: "2"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"DetonatingGainFire": 480, "DetonatingStages": 4, "ManaCost": 31})
	m.Groups[0].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{"DetonatingGainFire": 600, "DetonatingStages": 5, "ManaCost": 31})
}

func TestPoisonArrowMissAndGas(t *testing.T) {
	w, m := arrowModel(t, "PoisonBurstArrow")
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	if s := modelResult(t, w, m).Stats; s["FullAilmentDPS"] != 0 {
		t.Fatal("Вспышка при промахе", s["FullAilmentDPS"])
	}
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	plain := modelResult(t, w, m)
	m.Groups[0].Gems[0].Quality = 20
	quality := modelResult(t, w, m)
	if plain.Stats["FullAilmentDPS"] <= 0 {
		t.Fatal(plain.Issues)
	}
	checkValues(t, quality, map[string]float64{"FullAilmentDPS": 1.1 * plain.Stats["FullAilmentDPS"], "FullHitDPS": plain.Stats["FullHitDPS"]})

	w, m = arrowModel(t, "GasArrow")
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	gas := modelResult(t, w, m)
	if gas.Stats["FullAilmentDPS"] <= 0 || gas.Stats["FullHitDPS"] != 0 {
		t.Fatal("Облако на земле не требует попадания", gas.Issues)
	}
	checkValues(t, gas, map[string]float64{"Group1GasPeakRadius": 3.24, "SkillEffectSeconds": 4})
}

func TestOneNecroticPoisonAcrossClouds(t *testing.T) {
	trap := &damageGroup{link: &linkedAction{}}
	arrow := &damageGroup{gas: &gasSource{unconditional: true}}
	p := poisonSeries{clouds: []gasCloud{
		{owner: trap, end: 10, weight: 2, dps: 3},
		{owner: arrow, end: 4, weight: 1, dps: 5},
	}}
	p.advance(8)
	p.advance(12)
	if trap.poisonDamage != 18 || trap.link.cloud.damage != 18 || arrow.poisonDamage != 20 || len(p.clouds) != 0 {
		t.Fatal(trap.poisonDamage, arrow.poisonDamage, len(p.clouds))
	}
}
