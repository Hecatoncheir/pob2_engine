package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
	"testing"
)

func TestKhatalIntervals(t *testing.T) {
	g := &damageGroup{ready: 14}
	g.damage.Stats = map[string]float64{"Cooldown": 14}
	g.damage.Mods.Add("CooldownRecovery", modifier.Increase, 20, "tree")
	var k khatalClock
	k.register([]*damageGroup{g})
	s := map[string]float64{}
	k.grant(2, 7, s)
	k.grant(3, 3, s)
	if s["KhatalPeak"] != 8 || s["KhatalPickups"] != 10 || k.boundary(20) != 12 {
		t.Fatal(s, k.ends)
	}
	// При исходных +20% оставалось 12 с работы. После 1 с при +55%
	// остаток пересчитывается со скоростью +60%. Готовность раньше 12 с.
	want := 3 + (12*120.-155)/160
	if math.Abs(g.ready-want) > 1e-8 {
		t.Fatal(g.ready, want)
	}
	k.expire(12, s)
	if len(k.ends) != 3 || s["KhatalCooldownPct"] != 15 || math.Abs(g.ready-want) > 1e-8 {
		t.Fatal(s, k.ends, g.ready)
	}
	k.expire(13, s)
	if g.damage.Stats["Cooldown"] != 14 || s["KhatalCooldownPct"] != 0 {
		t.Fatal(s, g.damage.Stats)
	}
}

func TestKhatalStock(t *testing.T) {
	g := &damageGroup{grenade: &useStock{stock: 0, next: 4}}
	g.damage.Stats = map[string]float64{"Cooldown": 4, "StoredUses": 2}
	var k khatalClock
	k.register([]*damageGroup{g})
	s := map[string]float64{}
	k.grant(1, 10, s)
	if math.Abs(g.grenade.next-(1+3/1.4)) > 1e-8 {
		t.Fatal(g.grenade)
	}
	k.grant(5, 1, s)
	if g.grenade.stock != 1 || math.Abs(g.grenade.next-6) > 1e-8 {
		t.Fatal(g.grenade)
	}
}

func TestKhatalStorm(t *testing.T) {
	spell := &stormSkill{damageGroup: &damageGroup{}}
	b := stormRun{stormPlan: &stormPlan{bolt: spell, stats: map[string]float64{"ManaKhatal": 1}}, nextBolt: 4, out: map[string]float64{}}
	b.f.seconds = 15
	b.f.now = 1
	if !b.stormRemnant(true, 20) || math.Abs(b.nextBolt-(1+3/1.05)) > 1e-8 || len(b.events) != 1 {
		t.Fatal(b.nextBolt, b.events)
	}
	b.f.now = 11
	b.shiftStormTimers(false)
	if b.out["KhatalCooldownPct"] != 0 {
		t.Fatal(b.out)
	}
	b.stats["ManaToAllies"] = 1
	b.stats["RemnantAllies"] = 2
	if b.stormRemnant(true, 20) || b.out["ManaAllyPotential"] != 40 || b.out["AllyKhatalPickups"] != 2 {
		t.Fatal(b.out)
	}
}
