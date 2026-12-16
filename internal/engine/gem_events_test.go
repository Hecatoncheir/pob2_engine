package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestInvocationCostAndInterval(t *testing.T) {
	f := fight{}
	b := triggerBank{cost: 100, capacity: 350, period: 2, nextInvocation: 2, gain: 1}
	f.charge(&b, 425)
	if b.energy != 350 || b.invocations != 0 || b.boundary(0, 4) != 2 {
		t.Fatal(b)
	}
	f.now = 2
	f.charge(&b, 0)
	if b.energy != 50 || b.invocations != 1 || f.steps != 3 {
		t.Fatal(b, f.steps)
	}
	f.now = 4
	f.charge(&b, 45)
	if b.energy != 95 || b.invocations != 1 {
		t.Fatal(b)
	}
	f.now = 6
	f.charge(&b, 5)
	if b.energy != 0 || b.invocations != 2 || f.steps != 4 {
		t.Fatal(b, f.steps)
	}
}

func TestIncomingTriggerWithoutDamage(t *testing.T) {
	b := &triggerBank{profile: clientmeta.Trigger{Hit: 2, ShieldCost: 5}, capacity: 100, gain: 1}
	f := fight{banks: []*triggerBank{b}}
	f.fromIncoming(30)
	if b.energy != 8 {
		t.Fatal(b.energy)
	}
	b.override = true
	f.fromIncoming(30)
	if b.energy != 8 {
		t.Fatal(b.energy)
	}
}

func TestSealsCarryFractionAndCap(t *testing.T) {
	g := damageGroup{seals: &sealBank{limit: 3, interval: 2, repeats: 1, projectiles: 2, echoes: 1}}
	var p strikePlan
	for _, v := range []struct {
		at   float64
		want int
	}{{1, 0}, {2, 1}, {11, 3}, {12, 0}, {13, 1}} {
		if got := g.openSeals(v.at, &p); got != v.want {
			t.Fatal(v, got)
		}
	}
	if g.seals.extra != 10 || p.repeats != 5 {
		t.Fatal(g.seals, p.repeats)
	}
}

func TestSharedMarkExpiresAndCannotRefresh(t *testing.T) {
	g := build.Gem{ID: "Metadata/Items/Gem/SkillGemFreezingMark", Level: 10, Quality: 20}
	r := calculation.Result{Stats: map[string]float64{}}
	prepareFreezingMark(&r, g, clientmeta.Actions(g.ID)[0].Root, nil, "test")
	f := frostMeter{threshold: 150, mark: newFreezingMark(r.Stats, 0)}
	d := native.SkillDamage{Stats: map[string]float64{"ColdAverage": 100, "AverageDamage": 100}}
	if f.mark.cold(1) != 0 || !f.hit(d, 1, 20) || f.mark.cold(2) != 30 || f.mark.multiplier(2) != 1 {
		t.Fatal(f, r.Stats)
	}
	group := damageGroup{damage: d}
	group.applyMark(f.mark.cold(2), 2)
	if d.Stats["ColdAverage"] != 100 || group.damage.Stats["ColdAverage"] != 130 || group.markWeight != 60 {
		t.Fatal(d.Stats, group)
	}
	f.mark.consume(6)
	if f.mark.cold(11) != 0 {
		t.Fatal(f)
	}
	late := newFreezingMark(r.Stats, 0)
	late.consume(8)
	if late.cold(9) != 0 {
		t.Fatal(late)
	}
}

func TestAftershocksRespectPendingLimit(t *testing.T) {
	b := &followup{delay: 2, limit: 1, normal: &damageGroup{}}
	g := &damageGroup{series: &attackSeries{id: "EarthquakePlayer", follow: b}}
	f := fight{}
	f.scheduleAttack(g, 1)
	f.now = 1
	f.scheduleAttack(g, 1)
	f.releaseAttacks(true)
	if b.pending != 1 || b.skipped != 1 || len(f.attacks) != 1 || f.attacks[0].at != 2 {
		t.Fatal(b, f.attacks)
	}
}

func TestTotemSpeedDoesNotGrowPastCap(t *testing.T) {
	p := pulseStream{start: 1, at: 2}
	e := &effigyPlan{interval: 1, bonus: 100, cap: 100}
	for range 4 {
		p.nextVolley(e)
	}
	if p.at != 4 || p.volley != 4 {
		t.Fatal(p)
	}
}
