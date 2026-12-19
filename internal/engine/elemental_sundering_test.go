package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func sunderingBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := spearfieldBuild(t)
	skill := rotationGem("SkillGemElementalSundering", 10)
	skill.ID = "Metadata/Items/Gem/SkillGemElementalSundering"
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "4"}
	return w, m
}

func TestElementalSunderingOnlyExplodesOncePerAilment(t *testing.T) {
	w, m := sunderingBuild(t)
	m.Config["enemyFrozen"] = build.ConfigValue{Value: "true"}
	// 5–9 × 719% даёт 36–65, один взрыв даёт 50,5 урона за 4 секунды.
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 719, "ColdAverage": 50.5, "Group1Strikes": 1, "FullDPS": 50.5 / 4,
	})
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].StatSet = 2
	m.Config["enemyIgnited"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 510, "FireAverage": 36, "Group1Strikes": 1, "FullDPS": 36.0 / 4,
	})
}

func TestElementalSunderingNeedsMatchingAilmentInRange(t *testing.T) {
	w, m := sunderingBuild(t)
	m.Config["enemyShocked"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Strikes": 0, "FullDPS": 0})
	m.Groups[0].Gems[0].StatSet = 3
	m.Config["enemyDistance"] = build.ConfigValue{Value: "5.1"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Strikes": 0, "FullDPS": 0})
	m.Groups[0].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"Group1Strikes": 1, "FullDPS": 20.0 / 4, "SkillRadius": 52,
	})
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if _, ok := r.Stats["AttackDamagePct"]; ok {
		t.Fatal("Булава не подходит")
	}
}
