package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"testing"
)

func TestDarknessRemnants(t *testing.T) {
	for _, tc := range []struct {
		delay string
		gain  float64
	}{{"0", 3}, {"1", 3}, {"13", 0}} {
		w, m := trapModel(t, "NullTrap")
		m.Groups[0].Gems[0].Level = 10
		m.Config["rotationSeconds"] = build.ConfigValue{Value: "4"}
		m.Config["trapKillsPerSecond"] = build.ConfigValue{Value: "1"}
		m.Config["engulfedKills"] = build.ConfigValue{Value: "true"}
		m.Config["darkRemnantDelay"] = build.ConfigValue{Value: tc.delay}
		r := modelResult(t, w, m)
		requireNoGemLimit(t, r)
		checkValues(t, r, map[string]float64{"EngulfedApplied": 1, "EngulfedExplosions": 1, "DarknessGained": tc.gain})
	}
}
func TestDarknessContact(t *testing.T) {
	var f fight
	v := &f.gems.night
	v.enabled = true
	v.pool.cap = 100
	v.engulf.until = 2
	f.gems.stats = map[string]float64{}
	f.darkImpales(10, 30)
	f.darkImpales(10, 40)
	if v.pool.current != 50 {
		t.Fatal(v.pool.current)
	}
	f.now = 1
	f.darkImpales(10, 10)
	f.now = 2
	f.darkImpales(10, 10)
	if v.pool.current != 60 {
		t.Fatal(v.pool.current)
	}
}
func TestDarknessCriticalWindow(t *testing.T) {
	var f fight
	v := &f.gems.night
	v.enabled = true
	v.pool.cap = 30
	v.regen = 3
	v.critUntil = 4
	f.rage.current = 25
	f.rage.cap = 30
	f.gems.stats = map[string]float64{}
	f.advanceDarkness(7)
	if v.pool.current != 12 || f.rage.current != 18 {
		t.Fatal(v.pool.current, f.rage.current)
	}
	f.rage.restore(12)
	f.darkLimit()
	if v.pool.current != 0 {
		t.Fatal(v.pool.current)
	}
}
func TestDarknessGuard(t *testing.T) {
	f := fight{defence: &sharedDefence{}}
	v := &f.gems.night
	v.pool.current = 30
	v.guard, v.duration = 8, 4
	f.gems.stats = map[string]float64{}
	f.consumeDarkness(&damageGroup{}, 30)
	p := &f.defence.series
	p.at = 3
	if n := p.guardHit(100, f.gems.stats); n != 0 {
		t.Fatal(n)
	}
	p.at = 4
	if n := p.guardHit(100, f.gems.stats); n != 100 {
		t.Fatal(n)
	}
}
func TestDarknessSparks(t *testing.T) {
	for _, name := range []string{"EmpoweredSparks", "EmpoweredSparksTwo"} {
		item := terrainExample{Weapon: "staff", Skills: []string{"Gems/SkillGemKillingPalm", "Gem/SkillGemFireball"}, Support: "Gems/SupportGem" + name, Config: map[string]string{"enemyLifePct": "5", "grantedProjectilesOnTarget": "6"}}
		key := "Group1TriggeredEmpoweredSparkPlayer"
		if name == "EmpoweredSparksTwo" {
			key += "Two"
		}
		r := item.run(t, 10)
		requireNoGemLimit(t, r)
		checkValues(t, r, map[string]float64{key + "Triggers": 3, key + "Strikes": 12})
		item.Config["enemyLifePct"] = "100"
		checkValues(t, item.run(t, 10), map[string]float64{key + "Triggers": 0, key + "Strikes": 0})
	}
}
func TestDarknessChargeSource(t *testing.T) {
	var c chargeSet
	c.pools[power] = chargePool{limit: 1, duration: 20}
	v := &chargeGift{limit: 3, kind: power}
	g := &damageGroup{chargeGifts: []*chargeGift{v}}
	c.award(&damageGroup{}, power, 0, 1)
	c.award(g, power, 0, 1)
	if v.remaining != 0 {
		t.Fatal("Чужой или потерянный заряд выдал усиление")
	}
	c.pools[power].spend(1, 0)
	c.award(g, power, 0, 1)
	if v.remaining != 3 {
		t.Fatal(v.remaining)
	}
}
