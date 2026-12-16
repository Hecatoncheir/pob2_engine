package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"testing"
)

func mageBuild(t *testing.T, name string) (*Workbench, build.Model) {
	t.Helper()
	w, m := chainTotem(t)
	id := "Metadata/Items/Gems/SkillGem" + name
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups[0].Gems[0] = build.Gem{ID: id, Level: 10, Enabled: true}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	return w, m
}

func TestMageCombat(t *testing.T) {
	for _, test := range []struct {
		name string
		hit  float64
	}{{"SkeletalFrostMage", 49.95}, {"SkeletalStormMage", 58.86}} {
		w, m := mageBuild(t, test.name)
		m.Groups[0].MinionCount = 2
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{"MinionAverageDamage": test.hit, "MinionAttackRate": .8, "Group1MinionAttacks": 16, "FullDPS": test.hit * 1.6, "FullMinionDPS": test.hit * 1.6, "MinionCommands": 0})
		m.Config["rotationSeconds"] = build.ConfigValue{Value: "2.49"}
		r = modelResult(t, w, m)
		checkValues(t, r, map[string]float64{"Group1MinionAttacks": 2, "FullDPS": test.hit * 2 / 2.49})
	}
}

func TestCommandRequiresTarget(t *testing.T) {
	w, m := mageBuild(t, "SkeletalStormMage")
	m.Config["minionSpecial"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MinionCommands": 0, "MinionCommandMana": 0, "Group1MinionAttacks": 8})
	m.Config["deadSkeletons"] = build.ConfigValue{Value: "1"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MinionCommands": 1, "MinionCommandMana": 53, "Group1CommandHits": 1})
}

func TestCreatureScale(t *testing.T) {
	p, ok := clientmeta.Creature("SummonSkeletalFrostMagesPlayer")
	if !ok || p.Basic.Value(20, "spell_minimum_base_cold_damage") != 36 || p.Basic.Value(20, "spell_maximum_base_cold_damage") != 54 {
		t.Fatal(p.Basic)
	}
}
