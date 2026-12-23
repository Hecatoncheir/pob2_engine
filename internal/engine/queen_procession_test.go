package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestQueenProcessionPulseCapacityDependsOnSprintAndReach(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gem/SkillGemAscendancyQueensProcession"
	w.Gems = append(w.Gems, gem{ID: id, Name: "Queen's Procession"})
	m.Class, m.Ascendancy = "Huntress", "Ritualist"
	m.ClassID, m.AscendancyID = 8, 3
	m.Config[ritualistQuest] = build.ConfigValue{Value: "true"}
	m.Nodes = []int{50459, 22661, 30233, 30100, 38813}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3"}
	m.Config["sprinting"] = build.ConfigValue{Value: "true"}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"QueenProcessionImpalesPerHit": 2, "QueenProcessionImpaleMorePct": 200, "QueenProcessionSelfStunMorePct": 300,
		"QueenProcessionAttackDamagePct": 40, "QueenProcessionPulseSeconds": 0.3,
		"QueenProcessionSelfHitMin": 37, "QueenProcessionSelfHitMax": 55,
		"QueenProcessionPulseCapacity": 10, "QueenProcessionRadius": 35,
	})
	g := &m.Groups[0].Gems[0]
	g.Level, g.Quality = 20, 20
	high := modelResult(t, w, m)
	checkValues(t, high, map[string]float64{
		"QueenProcessionAttackDamagePct": 65, "QueenProcessionPulseSeconds": 0.3 / 1.1,
		"QueenProcessionSelfHitMin": 79, "QueenProcessionSelfHitMax": 118,
		"QueenProcessionPulseCapacity": 11, "QueenProcessionRadius": 35,
	})
	if high.Stats["FullDPS"] != 0 {
		t.Fatal("Появился урон с неподтверждённым базовым диапазоном")
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3.51"}
	if modelResult(t, w, m).Stats["QueenProcessionPulseCapacity"] != 0 {
		t.Fatal("Цель за пределами роя")
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3"}
	m.Config["sprinting"] = build.ConfigValue{Value: "false"}
	if modelResult(t, w, m).Stats["QueenProcessionPulseCapacity"] != 0 {
		t.Fatal("Рой работает без спринта")
	}
	m.Config["sprinting"] = build.ConfigValue{Value: "true"}
	m.Nodes = m.Nodes[:len(m.Nodes)-1]
	if modelResult(t, w, m).Stats["QueenProcessionPulseSeconds"] != 0 {
		t.Fatal("Учтена Процессия царицы без дарующего узла")
	}
}
