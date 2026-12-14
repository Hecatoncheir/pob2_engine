package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestProfileArmour(t *testing.T) {
	w, m := maceBuild(t)
	automatic := modelResult(t, w, m)
	if automatic.Stats["EnemyArmour"] <= 0 {
		t.Fatal("не применена базовая броня")
	}
	m.Config["useEnemyArmour"] = build.ConfigValue{Value: "false"}
	orig := modelResult(t, w, m).Stats["FullDPS"]
	delete(m.Config, "useEnemyArmour")
	m.Config["enemyProfile"] = build.ConfigValue{Value: "normal"}
	m.Config["enemyLevel"] = build.ConfigValue{Value: "82"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyArmour": 5375})
	if r.Stats["FullDPS"] >= orig {
		t.Fatal("Броня выбранной цели не снижает урон")
	}
	m.Config["useEnemyArmour"] = build.ConfigValue{Value: "false"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": orig})
	m.Config["enemyArmour"] = build.ConfigValue{Value: "1000"}
	m.Config["enemyArmourBreak"] = build.ConfigValue{Value: "900"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"EnemyArmour": 100, "EnemyArmourLost": 900})
	m.Config["enemyPhysicalReduction"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": orig})
}

func TestArmourStateIsLocal(t *testing.T) {
	w, m := maceBuild(t)
	m.Config["enemyArmour"] = build.ConfigValue{Value: "0"}
	orig := modelResult(t, w, m).Stats["FullDPS"]
	m.Config["enemyArmourBreak"] = build.ConfigValue{Value: "300"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": orig})
	m.Config["enemyArmour"] = build.ConfigValue{Value: "200"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"EnemyArmourLost": 200, "FullDPS": orig * 1.25, "FullPhysicalBonusDPS": orig * .25})
	if _, ok := m.Config["enemyBrokenArmour"]; ok {
		t.Fatal("Вычисленное состояние записано в исходную сборку")
	}
	m.Config["enemySunderedArmour"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": orig * 1.50})
	delete(m.Config, "enemyArmourBreak")
	checkWarning(t, modelResult(t, w, m), "config.enemySunderedArmour")
}

func TestMinionHitsAndArmour(t *testing.T) {
	s := map[string]float64{"MinionAverageDamage": 100, "MinionAttackRate": 1, "MinionCount": 2, "SummonSeconds": 1}
	g := damageGroup{damage: native.SkillDamage{Stats: s, Target: native.Target{Armour: 1000}}}
	// По одному удару усиленного и обычного зомби.
	g.summonedHits(0, 1, 3, 2, 1)
	if math.Abs(g.minionPart().Hits-(50+200*2.0/3)) > 1e-8 {
		t.Fatal(g.minionPart())
	}
	s["MinionDPS"] = 100
	a := specialAttack{group: &g, primed: true, rule: clientmeta.Special{Kind: "boneshatter", CooldownMS: 1000, Hit: 20000, Wave: 10000}}
	a.finish(s, 1)
	if math.Abs(a.total.hits-2*(50+200*2.0/3)) > 1e-8 {
		t.Fatal(a.total.hits)
	}
}

func TestSniperBonusSkipsFire(t *testing.T) {
	target := native.Target{BrokenArmour: true}
	stats := map[string]float64{"MinionAverageDamage": 100, "MinionDPS": 100}
	g := damageGroup{damage: native.SkillDamage{Stats: stats, Target: target}, minion: true, rate: 1}
	g.special = &specialAttack{group: &g, count: 1, commands: []float64{1}, detonate: true, rule: clientmeta.Special{Kind: "gas", Hit: 10000, Explosion: 20000}}
	g.special.finish(stats, 1)
	r := calculation.Result{Stats: stats}
	rotation([]*damageGroup{&g}, 1, &r)
	checkValues(t, r, map[string]float64{"FullDPS": 325, "FullPhysicalBonusDPS": 25, "MinionSpecialDPS": 325})
}
