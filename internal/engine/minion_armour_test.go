package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func minionAgainstChangingArmour() *damageGroup {
	s := map[string]float64{"MinionAverageDamage": 100, "MinionAttackRate": 1, "MinionCount": 1}
	t := native.Target{Armour: 1000}
	a := &armourEvents{trackMinions: true, base: 1000, left: 1000}
	return &damageGroup{damage: native.SkillDamage{Target: t, Stats: s}, minion: true, minions: a, rate: 1, minionSeconds: 4}
}

func TestSummonBeforeBreak(t *testing.T) {
	g := minionAgainstChangingArmour()
	g.damage.Stats["SummonSeconds"] = 1
	g.summonedHits(0, 4, 1, 1, 4)
	a := g.minions
	a.apply(2, 1000, 2)
	a.record(2)
	a.sundered = true
	a.record(3)
	a.advance(4)
	g.reportTimeline(map[string]float64{}, 4)
	got := g.minionPart()
	// Секунды 1, 2, 3, 4 дают 50, 125, 150 и 50 урона.
	if got.Hits != 75 || got.BreakBonus != 18.75 || g.damage.Target.Armour != 1000 {
		t.Fatal(got)
	}
}

func TestMinionArmourExpiryInFlight(t *testing.T) {
	g := minionAgainstChangingArmour()
	g.damage.Stats["SummonSeconds"] = 1
	g.damage.Stats["MinionTravelSeconds"] = .5
	g.summonedHits(1, 2.5, 3, 2, 4)
	g.minions.history = armourHistory{{at: 1, broken: true}, {at: 2.5, left: 1000}}
	g.reportTimeline(map[string]float64{}, 4)
	got := g.minionPart()
	// К первому удару эффект закончился. Усиленный зомби бьёт на 200 до брони.
	if math.Abs(got.Hits-(50+200*2.0/3)/2) > 1e-9 || got.BreakBonus != 0 {
		t.Fatal(got)
	}
}

func TestMinionRegularAndCommand(t *testing.T) {
	g := minionAgainstChangingArmour()
	g.minions.history = armourHistory{{at: 1, broken: true}, {at: 3, left: 1000}}
	normal := g.minionPart()
	if normal.Hits != 75 || normal.BreakBonus != 12.5 {
		t.Fatal(normal)
	}
	// Два выстрела на разных состояниях. Огонь не получает обычный бонус.
	a := specialAttack{group: g, commands: []float64{1, 3}, count: 2, detonate: true, rule: clientmeta.Special{Kind: "gas", Hit: 10000, Explosion: 10000}}
	a.finish(map[string]float64{}, 4)
	if a.extra.hits != 87.5 || a.extra.bonus != 6.25 || a.total.hits != 125 || a.total.bonus != 12.5 {
		t.Fatal(a.extra, a.total)
	}
}

func TestMinionSpecialOnBoundary(t *testing.T) {
	g := minionAgainstChangingArmour()
	g.minions.history = armourHistory{{at: 1, broken: true}, {at: 3, left: 1000}}
	a := specialAttack{group: g, primed: true, rule: clientmeta.Special{Kind: "boneshatter", Hit: 10000, Wave: 10000, CooldownMS: 2000}}
	a.finish(map[string]float64{}, 4)
	if a.count != 2 || a.extra.hits != 75 || a.extra.bonus != 12.5 {
		t.Fatal(a)
	}
}
