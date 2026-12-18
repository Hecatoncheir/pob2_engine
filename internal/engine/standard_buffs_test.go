package engine

import (
	"math"
	"testing"
)

func TestStandardDeferredLife(t *testing.T) {
	s := map[string]float64{}
	p := defenceSeries{at: 1, life: 1000, vaalEnd: 2, vaalPct: 30, runeEnd: 2, runeGuard: 75}
	if hit := p.standardGuard(175, s); hit != 70 || p.runeGuard != 0 || s["BloodGroundDeferred"] != 30 {
		t.Fatal(hit, p.runeGuard, s)
	}
	p.payDebt(3, s)
	p.at = 3
	p.payDebt(8, s)
	if p.life != 970 || s["DeferredLifeLost"] != 30 || len(p.deferred) != 0 {
		t.Fatal(p.life, s)
	}
	if hit := p.standardGuard(100, s); hit != 100 {
		t.Fatal("Усиление действовало после выхода", hit)
	}
}
func TestStandardPlating(t *testing.T) {
	f := fight{seconds: 20}
	f.gems.stats = map[string]float64{}
	v := &f.gems.standards.plate
	v.gain, v.limit, v.more, v.duration = 5, 10, 4, 8
	for _, at := range []float64{0, 2, 4} {
		f.now = at
		f.scavengePlating()
	}
	if v.armourPct(8) != 40 || v.armourPct(10) != 20 || v.armourPct(12) != 0 {
		t.Fatal(v.ends)
	}
}
func TestStandardEvasion(t *testing.T) {
	s := map[string]float64{"Armour": 100, "EvadeChance": 20, "EstimatedHitTaken": 80}
	restore := swapDefence(s, map[string]float64{"Armour": 150, "EvadeChance": 25, "EstimatedHitTaken": 70})
	s["IncomingHits"]++
	if s["EstimatedHitTaken"] != 70 || s["EvadeChance"] != 25 {
		t.Fatal(s)
	}
	restore()
	if s["Armour"] != 100 || s["EvadeChance"] != 20 || s["EstimatedHitTaken"] != 80 || s["IncomingHits"] != 1 {
		t.Fatal(s)
	}
}
func TestStandardFury(t *testing.T) {
	f := fight{seconds: 10}
	f.gems.stats = map[string]float64{}
	f.life.cap, f.life.current = 999, 900
	f.rage.cap = 30
	v := &f.gems.standards.feast
	v.forced, v.rage, v.life, v.lifetime, v.interval, v.delay = true, 7, 12, 8, 2, 1
	f.furiousRemnant(false)
	if f.rage.current != 0 || f.life.current != 900 {
		t.Fatal(f.rage.current, f.life.current)
	}
	f.now = 1
	f.collectFury()
	if f.rage.current != 7 || math.Abs(f.life.current-912) > 1e-8 {
		t.Fatal(f.rage.current, f.life.current)
	}
}
