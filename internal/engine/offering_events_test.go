package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

func ritualModel(t *testing.T, name, support string, options map[string]string, others ...string) calculation.Result {
	t.Helper()
	w, m := rotationModel(t)
	a := rotationGem("SkillGem"+name, 10)
	if name == "ProfaneRitual" || name == "SoulOffering" || name == "FeastOfFlesh" || name == "BloodSacrifice" || name == "AscendancySorceryWard" {
		a.ID = "Metadata/Items/Gem/SkillGem" + name
	}
	w.Gems = append(w.Gems, gem{ID: a.ID})
	m.Groups[0].Gems = []build.Gem{a}
	if support != "" {
		id := "Metadata/Items/Gem/SupportGem" + support
		m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: id, Level: 1, Enabled: true})
		w.Gems = append(w.Gems, gem{ID: id, Support: true})
	}
	for _, other := range others {
		m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{rotationGem("SkillGem"+other, 10)}})
	}
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "10"}}
	for k, v := range options {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	return modelResult(t, w, m)
}

func TestOfferingAdditionalSkeleton(t *testing.T) {
	run := func(n, support string) calculation.Result {
		return ritualModel(t, "SoulOffering", support, map[string]string{"offeringSkeletons": n}, "Fireball")
	}
	one, two := run("1", "DanseMacabre"), run("2", "DanseMacabre")
	checkValues(t, one, map[string]float64{"OfferingSpellDamagePct": 47})
	checkValues(t, two, map[string]float64{"OfferingSpellDamagePct": 61.1})
	if two.Stats["Group2DPS"] <= one.Stats["Group2DPS"] {
		t.Fatal("Подношение не усилило огненный шар")
	}
	sacrifice := run("1", "Ablation")
	if sacrifice.Stats["RotationLifeSpent"] <= 0 {
		t.Fatal("Нет жертвы здоровья")
	}
	checkValues(t, sacrifice, map[string]float64{"OfferingSpellDamagePct": 61.1})
}

func TestOfferingTiming(t *testing.T) {
	run := func(limit string) calculation.Result {
		return ritualModel(t, "SoulOffering", "Guatelitzi", map[string]string{"offeringSkeletons": "1", "offeringSpikeLifetime": limit})
	}
	full, early := run("6"), run("3.9")
	if full.Stats["OfferingPowerCharges"] != 1 || early.Stats["PowerChargesGained"] != 0 || full.Stats["OfferingLifeRecovered"] <= 0 {
		t.Fatal("Время жизни шипа")
	}
}

func TestOfferingMinion(t *testing.T) {
	run := func(count string) calculation.Result {
		return ritualModel(t, "PainOffering", "", map[string]string{"offeringSkeletons": count}, "SkeletalReaver")
	}
	boosted, base := run("1"), run("0")
	if boosted.Stats["Group2DPS"] <= base.Stats["Group2DPS"] || base.Stats["RotationManaSpent"] > 0 {
		t.Fatal("Проверка усиления скелета")
	}
}

func TestRitualCompletion(t *testing.T) {
	run := func(seconds string) calculation.Result {
		return ritualModel(t, "ProfaneRitual", "", map[string]string{"nearbyCorpses": "1", "rotationSeconds": seconds})
	}
	short, full := run("2"), run("3")
	checkValues(t, full, map[string]float64{"ProfaneRitualsCompleted": 1, "FullDPS": 8222.0 / 60 * 2 / 3, "Group1Uses": 1, "PowerChargesGained": 1})
	if short.Stats["PowerChargesGained"] != 0 || short.Stats["FullDPS"] <= 0 {
		t.Fatal("Незавершённый ритуал")
	}
}

func TestExtractionConsumesDecay(t *testing.T) {
	run := func(amount string) calculation.Result {
		return ritualModel(t, "SoulExtraction", "", map[string]string{"initialDecay": amount})
	}
	empty, rich := run("0"), run("500")
	seconds := 500 * 60.0 / 23021
	checkValues(t, empty, map[string]float64{"FullDPS": 1693.0 / 60, "DecayConsumed": 0, "ExtractionActiveSeconds": 10})
	checkValues(t, rich, map[string]float64{"FullDPS": (1693*(10-seconds) + 16928*seconds) / 600, "DecayConsumed": 500, "ExtractionEmpoweredSeconds": seconds})
}

func TestGemFieldDamagesOnlyInside(t *testing.T) {
	run := func(name string) calculation.Result {
		return ritualModel(t, name, "", map[string]string{"burningFieldSeconds": "5", "expiredDiskRate": "0.2"})
	}
	checkValues(t, run("TriggeredSandDiskBloodGround"), map[string]float64{"FullDPS": 5995.0 / 60 * .4, "DiskBloodGroundSeconds": 4})
	checkValues(t, run("Radiance"), map[string]float64{"FullDPS": 29.6, "FullHitDPS": 0, "RadianceRadius": 24})
	checkValues(t, run("Flamewalker"), map[string]float64{"FullDPS": 30.75, "FullHitDPS": 0, "FlamewalkerSpreadDelay": .5})
}
