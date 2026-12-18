package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

func fateModel(t *testing.T, active, support string, options map[string]string) calculation.Result {
	t.Helper()
	w, m := rotationModel(t)
	a := rotationGem("SkillGemSkeletalReaver", 10)
	if active == unearthGem {
		a.ID = active
		w.Gems = append(w.Gems, gem{ID: active, Damage: map[int][]any{10: {"physical", 10.0, 20.0}}})
	}
	w.Gems = append(w.Gems, gem{ID: support, Support: true})
	m.Groups[0].Gems = []build.Gem{a, {ID: support, Enabled: true, Level: 1}}
	m.Config = map[string]build.ConfigValue{"minionCount": {Value: "2"}, "campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "10"}, "minionLifeBase": {Value: "1000"}}
	for key, value := range options {
		m.Config[key] = build.ConfigValue{Value: value}
	}
	return modelResult(t, w, m)
}

func TestMinionFateLegion(t *testing.T) {
	for _, tc := range []struct {
		rank      string
		self, dps float64
	}{{"", 100, 30}, {"Two", 80, 30}, {"Three", 200, 45}} {
		r := fateModel(t, unearthGem, "Metadata/Items/Gems/SupportGemInfernalLegion"+tc.rank, map[string]string{"nearbyCorpses": "4", "minionLifetime": "3"})
		checkValues(t, r, map[string]float64{"UnearthConstructs": 4, "Group1LegionSelfDPS": tc.self, "Group1LegionIgniteDPS": tc.dps})
	}
}

func TestMinionFateThreshold(t *testing.T) {
	const id = "Metadata/Items/Gem/SupportGemMinionInstability"
	run := func(seconds string) calculation.Result {
		return fateModel(t, unearthGem, id, map[string]string{"nearbyCorpses": "4", "minionLifetime": seconds, "minionLossPerSecond": "100"})
	}
	before, after := run("6.49"), run("6.50")
	checkValues(t, after, map[string]float64{"Group1MinionExplosions": 4, "Group1MinionExplosionDPS": 60, "FullDPS": before.Stats["FullDPS"] + 60})
	if before.Stats["Group1MinionExplosions"] != 0 {
		t.Fatal("Гибель до порога низкого здоровья")
	}
}

func TestMinionFatePersistent(t *testing.T) {
	run := func(name string) calculation.Result {
		return fateModel(t, "", "Metadata/Items/Gem/SupportGem"+name, map[string]string{"minionLifetime": "3", "alliedMinionsInRange": "2", "alliedMinionLife": "500", "alliedMinionMissingLife": "150"})
	}
	normal := run("Deathmarch")
	checkValues(t, normal, map[string]float64{"Group1DeathmarchRestored": 300, "Group1DeathmarchCleansed": 2, "Group1MinionActiveSeconds": 3})
	dps := normal.Stats["FullDPS"] / 3
	if dps <= 0 {
		t.Fatal("Нет атак скелетов")
	}
	checkValues(t, run("LastGasp"), map[string]float64{"Group1LastGaspSeconds": 4, "FullDPS": dps * 7})
	checkValues(t, run("TecrodsRevenge"), map[string]float64{"Group1LastGaspSeconds": 7, "FullDPS": dps * (3 + 7*1.4)})
	checkValues(t, run("Commandment"), map[string]float64{"FullDPS": 0, "MinionDPS": 0})
}

func TestMinionFateRecoup(t *testing.T) {
	r := fateModel(t, "", "Metadata/Items/Gems/SupportGemEssenceHarvest", map[string]string{"minionLifetime": "2", "initialMana": "0"})
	total := r.Stats["Mana"] * .16
	checkValues(t, r, map[string]float64{"Group1MinionDeathMana": total, "MinionDeathManaRestored": total})
	f := fight{mana: poolBudget{cap: 90}}
	f.gems.manaReturns = []manaReturn{{2, 6, 25}}
	f.gems.returnMana(&f, 0, 3)
	if f.mana.current != 25 {
		t.Fatal(f.mana.current)
	}
	f.gems.returnMana(&f, 3, 7)
	if f.mana.current != 90 {
		t.Fatal(f.mana.current)
	}
}
