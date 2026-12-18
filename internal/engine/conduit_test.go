package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestConduitUsesMaximumMana(t *testing.T) {
	mods := modifier.Additional("While you are not on Low Mana, you and Allies in your Presence have Unholy Might", "tree")
	mods = append(mods, modifier.Additional("Lose 5% of maximum Mana per Second", "tree")...)
	for _, tc := range []struct {
		free    float64
		initial string
		want    float64
	}{{40, "35", 0}, {40, "36", 30}, {30, "", 0}, {80, "", 30}} {
		m := build.Model{Config: map[string]build.ConfigValue{"initialMana": {Value: tc.initial}}}
		r := calculation.Result{Stats: map[string]float64{"Mana": 100, "ManaUnreserved": tc.free}, Modifiers: mods}
		conduit(m, &r)
		if r.Stats["LowManaThreshold"] != 35 || r.Stats["ManaLossPerSecond"] != 5 || r.Modifiers.Resolve("GainChaos", nil).Base != tc.want {
			t.Fatalf("%+v %v %v", tc, r.Stats, r.Modifiers)
		}
	}
}

func TestConduitChecksEachStrike(t *testing.T) {
	s := map[string]float64{"LowManaThreshold": 35, "ConduitActive": 1, "ConduitChaosDelta": -30, "AverageDamage": 135, "ChaosAverage": 35}
	g := damageGroup{damage: native.SkillDamage{Stats: s}}
	f := fight{mana: poolBudget{cap: 100, current: 40, loss: 5}}
	f.strikeOnce(&g, 1)
	f.advance(1)
	f.strikeOnce(&g, 2)
	f.mana.regen = 10
	f.advance(2)
	f.strikeOnce(&g, 1)
	d := g.meanDamage()
	if f.mana.current != 40 || g.conduitWeight != -60 || d.Stats["ChaosAverage"] != 35*float64(4)/3-20 || d.Stats["AverageDamage"] != 160 || s["AverageDamage"] != 135 {
		t.Fatal(f.mana, g.conduitWeight, d.Stats, s)
	}
}

func TestLossAtBoundaries(t *testing.T) {
	p := poolBudget{cap: 100, current: 100, loss: 5, regen: 2}
	p.refill(0, 40)
	if p.current != 0 || p.lost != 180 || p.recovered != 80 || p.spent != 0 {
		t.Fatal(p)
	}
	p.effects = []leechEffect{{rate: 8, end: 42}}
	p.refill(40, 44)
	if p.current != 4 || p.lost != 200 || p.restored != 16 {
		t.Fatal(p)
	}
	p.regen = 20
	p.refill(44, 54)
	if p.current != 100 || p.lost != 250 || p.recovered != 250 {
		t.Fatal(p)
	}
}

func TestPresenceBaseBeforeModifiers(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"presenceExposureBase": {Value: "20"}, "enemyUnique": {Value: "true"}}}
	r := calculation.Result{Stats: map[string]float64{}, Modifiers: modifier.Additional("Enemies in your Presence have Exposure", "tree")}
	r.Modifiers.Add("ExposureEffect", modifier.Increase, 50, "test")
	target := native.Target{Resist: map[string]float64{"Cold": 40}}
	presenceExposure(m, &r, &target)
	if target.Resist["Cold"] != 25 || r.Stats["PresenceExposurePct"] != 15 {
		t.Fatal(target, r.Stats)
	}
}

func TestStormConduitChaosIsSeparate(t *testing.T) {
	stats := map[string]float64{"LowManaThreshold": 35, "ConduitActive": 1, "ConduitChaosDelta": -45, "CritChance": 50, "CritBonus": 100, "ChaosAverage": 60, "LightningAverage": 150}
	skill := stormProfile(&damageGroup{damage: native.SkillDamage{Stats: stats}})
	run := stormRun{stormPlan: &stormPlan{target: native.Target{Resist: map[string]float64{"Chaos": 50}}}}
	run.f.mana.current = 36
	if impact := run.damage(skill, false, skill.critBonus, 1, 0); impact.total() != 120 || impact.lightning != 100 {
		t.Fatal(impact)
	}
	run.f.mana.current = 35
	if impact := run.damage(skill, true, skill.critBonus, 1, 0); impact.total() != 210 || impact.lightning != 200 {
		t.Fatal(impact)
	}
}

func TestMinionConduitWindows(t *testing.T) {
	g := minionAgainstChangingArmour()
	g.damage.Stats["MinionWeight"] = 1
	g.damage.Target.Resist = map[string]float64{"Chaos": 50}
	f := fight{mana: poolBudget{cap: 100, current: 40, loss: 5}}
	plan := rotationPlan{fight: &f, groups: []*damageGroup{g}}
	r := calculation.Result{Stats: map[string]float64{"LowManaThreshold": 35}}
	plan.preparePresence(build.Model{}, &r)
	if g.presence != nil {
		t.Fatal("Условие присутствия выключено")
	}
	m := build.Model{Config: map[string]build.ConfigValue{"minionsInPresence": {Value: "true"}}}
	plan.preparePresence(m, &r)
	f.advance(2)
	f.mana.regen = 10
	f.advance(4)
	// До первой секунды и после третьей. Броня не уменьшает хаос.
	if got := g.basicMinionDPS(4, 4, 0); got.hits != 57.5 || got.chaos != 7.5 {
		t.Fatal(got)
	}
	g.summonedHits(0, 4, 1, 1, 4)
	s := map[string]float64{}
	g.damage.Stats["SummonSeconds"] = 1
	g.reportTimeline(s, 4)
	if got := g.minionPart(); got.Hits != 53.75 || s["Group0ConduitDPS"] != 3.75 {
		t.Fatal(got, s)
	}
}

func TestPresenceAcrossRecovery(t *testing.T) {
	p := &presenceTimeline{threshold: 35}
	budget := poolBudget{cap: 100, current: 45, loss: 5, presence: p}
	budget.refill(0, 1)
	budget.spend(10)
	budget.regen = 10
	budget.refill(1, 3)
	budget.refill(3, 4)
	if got := p.duration(0, 4); got != 3 {
		t.Fatal(got)
	}
	if got := p.count(summonWindow{hits: 4}, 1); got != 3 {
		t.Fatal(got)
	}
	g := minionAgainstChangingArmour()
	g.presence = p
	var damage minionDamage
	for _, at := range []float64{1, 2, 3, 4} {
		damage.commandChaos(g, at, 1)
	}
	if damage.chaos != 90 {
		t.Fatal(damage)
	}
}
