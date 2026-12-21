package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"testing"
)

func TestPassiveSourceScope(t *testing.T) {
	mods := modifier.Additional("You have Arcane Surge", "surge")
	mods.Add("ManaRegenRate", modifier.Increase, 40, "other")
	mods.Add("SurgeLifeInstead", modifier.Base, 1, "tree.58215")
	mods.Add("ArcaneSurgeEffect", modifier.Increase, 50, "test")
	applyArcaneEffect(mods)
	if mods.Resolve("ManaRegenRate", nil).Apply(100, modifier.Exact) != 140 || mods.Resolve("LifeRegenRate", nil).Apply(100, modifier.Exact) != 130 {
		t.Fatal(mods)
	}
}

func TestPassiveCombinedGlory(t *testing.T) {
	c := clientScenario{s: map[string]float64{}}
	c.mods.Add("GloryPerSecond", modifier.Base, .5, "tree.60949")
	c.mods.Add("GloryPerSecond", modifier.Base, .5, "tree.62406")
	c.mods.Add("GloryPerTick", modifier.Base, 3, "tree.52121")
	for seconds, want := range map[float64]float64{1: 0, 2: 5, 3.99: 5, 4: 10, 5: 10} {
		c.seconds = seconds
		c.glory()
		if c.s["GloryGenerated"] != want {
			t.Fatal(seconds, c.s)
		}
	}
}

func TestPassiveConditionalOutcomes(t *testing.T) {
	c := clientScenario{s: map[string]float64{"Life": 2000}, flags: native.Conditions{}}
	c.mods.Add("CorruptedBloodRemovalPct", modifier.Base, 2, "tree.52880")
	c.mods.Add("AllyRegenFromLife", modifier.Base, 1, "tree.34340")
	c.mods.Add("VampiricNextStrike", modifier.Base, 1, "tree.22247")
	c.mods.Add("MaxPowerChance", modifier.Base, 50, "test")
	c.hiddenPassives()
	if c.s["AllyLifeRegenFromHero"] != 20 || c.s["CorruptedBloodRemovedPerSecond"] != 40 || c.s["NextStrikeVampiricallyBoosted"] != 0 || c.s["ExpectedPowerChargesOnGain"] != 2 {
		t.Fatal(c.s)
	}
	c.flags["lifeFlaskUsed"] = true
	c.hiddenPassives()
	if c.s["NextStrikeVampiricallyBoosted"] != 1 {
		t.Fatal(c.s)
	}
}

func TestPassiveGloryWait(t *testing.T) {
	var a actionSeries
	a.required, a.gloryTick = 7, 5
	f := fight{seconds: 10}
	for _, now := range []float64{0, 1.9, 2, 2, 3.8, 4} {
		f.now = now
		if ready := a.gloryReady(&f); ready != 4 {
			t.Fatalf("Время %v, слава %v, готовность %v", now, a.glory, ready)
		}
	}
	if a.earned != 7 {
		t.Fatal(a.earned)
	}
}
