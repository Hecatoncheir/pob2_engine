package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestAttackAgainstDefaultTarget(t *testing.T) {
	w, m := maceBuild(t)
	m.Level = 90
	m.Config = map[string]build.ConfigValue{}
	// 6–10 при 86% дают 5–9. Меткость влияет и на подтверждение крита.
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"EnemyLevel": 85, "EnemyArmour": 6355, "Accuracy": 576, "HitChance": 82,
		"CritChance": 4.1, "SkillPartDPS": 7 * 1.041 * .82 * .25 / .79,
	})
	m.Config["enemyLevel"] = build.ConfigValue{Value: "90"}
	m.Config["enemyArmour"] = build.ConfigValue{Value: "0"}
	m.Config["critChance"] = build.ConfigValue{Value: "40"}
	m.Config["hitChance"] = build.ConfigValue{Value: "50"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"EnemyLevel": 90, "EnemyArmour": 0, "CritChance": 40, "SkillPartDPS": 7 * 1.4 * .5 / .79,
	})
}

func TestSpellPartAndRotation(t *testing.T) {
	for _, tc := range []struct {
		id, element, seconds string
		want                 map[string]float64
	}{
		{"SkillGemFlameWall", "fire", "10", map[string]float64{"SkillPartDPS": 13.65, "FullHitDPS": 0, "FullDotDPS": 12.285}},
		{"SkillGemFrostBomb", "cold", "4", map[string]float64{"BombExposurePct": 30, "BombDelaySeconds": 4, "Group1PulseHits": 0, "FullDPS": 0}},
		{"SkillGemFrostBomb", "cold", "5", map[string]float64{"Group1PulseHits": 1}},
	} {
		t.Run(tc.id+tc.seconds, func(t *testing.T) {
			w, m := supportModel(t)
			active := rotationGem(tc.id, 10)
			m.Groups[0].Gems = []build.Gem{active}
			w.Gems = append(w.Gems, gem{ID: active.ID, Damage: map[int][]any{10: {tc.element, 57., 86.}}})
			m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: tc.seconds}}
			result := modelResult(t, w, m)
			checkValues(t, result, tc.want)
			if result.Stats["SkillPartDPS"] <= 0 {
				t.Fatal("Нет оценки длительного применения")
			}
		})
	}
}

func TestPreviousClientRevision(t *testing.T) {
	const published = "159612de0efd139292300cf374677375f319462cabf85bf39d3db1781b4791f5"
	if !previousSnapshot(published) || previousSnapshot("0"+published[1:]) || formulaRevision("29") != published {
		t.Fatal("Допустим только опубликованный снимок предыдущей редакции")
	}
}
