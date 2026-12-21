package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestScenarioCurseDelay(t *testing.T) {
	var mods modifier.List
	mods.Add("CurseDelay", modifier.Increase, -40, "tree.21748")
	mods.Add("ExtraCurse", modifier.Base, 1, "test")
	if got := curseDelay(mods, 2); math.Abs(got-1.2) > 1e-8 {
		t.Fatal(got)
	}
	mods.Add("HexMaster", modifier.Base, 1, "tree.47759")
	mods.Add("CurseDelay", modifier.More, 25, "test")
	if got := curseDelay(mods, 2); math.Abs(got-3) > 1e-8 {
		t.Fatal(got)
	}
	mods.Add("CurseDelay", modifier.Increase, -80, "test")
	if got := curseDelay(mods, 2); got != 0 {
		t.Fatal(got)
	}
}

func TestScenarioManaCharges(t *testing.T) {
	for _, a := range []struct{ current, seconds, regular, want float64 }{
		{10, 10, 0, 0}, {9, 1.9, 0, 0}, {9, 2, 0, 1}, {8, 10, 1, 0}, {7, 10, 1, 1},
	} {
		if got := bonusFlaskCharges(0, a.seconds, a.current, a.regular, .5); got != a.want {
			t.Errorf("%+v, получено %g", a, got)
		}
	}
	f := fight{chargeFlask: 8, flasks: flaskBudget{manaCap: 20, lowManaRate: .5}}
	for _, now := range []float64{1.9, 2, 4, 5, 8} {
		f.refillFlasks(now)
		f.now = now
	}
	if f.chargeFlask != 10 || f.flasks.manaGained != 2 {
		t.Fatal(f.chargeFlask, f.flasks)
	}
	f.chargeFlask -= 3
	f.refillFlasks(12)
	if f.chargeFlask != 9 || f.flasks.manaGained != 4 {
		t.Fatal(f.chargeFlask, f.flasks)
	}
}

func TestScenarioArchonSources(t *testing.T) {
	m := combatTestModel(nil)
	setFlag(&m, "shieldRechargeStarted", true)
	var mods modifier.List
	mods.Add("RechargeArchon", modifier.Base, 1, "tree.42045")
	mods.Add("ManaArchon", modifier.Base, 1, "tree.27434")
	mods.Add("ArchonRecoveryRate", modifier.Increase, -30, "tree.11428")
	p := passiveFight{stats: map[string]float64{"Mana": 100}}
	p.windows(m, mods)
	ready := p.effects.ready
	if math.Abs(ready-(10+20/.7)) > 1e-8 || p.stats["ArchonFromRecharge"] != 1 {
		t.Fatal(ready, p.stats)
	}
	spell := &damageGroup{id: rotationGem("SkillGemFrostbolt", 10).ID}
	p.action(spell, ready-.01, 100)
	if p.stats["ElementalArchonActivations"] != 1 || p.stats["ArchonFromMana"] != 0 {
		t.Fatal(p.stats)
	}
	p.action(spell, ready, 100)
	if p.stats["ElementalArchonActivations"] != 2 || p.stats["ArchonFromMana"] != 1 || p.stats["ArchonFromRecharge"] != 1 {
		t.Fatal(p.stats)
	}
	c := clientScenario{m: combatTestModel(map[string]float64{"baseSpentMana": 90, "manaSpentTowardArchon": 10}), mods: mods, s: p.stats, flags: native.Conditions{}, seconds: 10}
	c.archonTriggers()
	if c.s["ManaArchonTriggers"] != 1 {
		t.Fatal(c.s)
	}
	c.flags["shieldRechargeStarted"] = true
	c.archonTriggers()
	if c.s["ManaArchonTriggers"] != 0 || c.s["RechargeArchonTriggers"] != 1 {
		t.Fatal(c.s)
	}
}

func TestScenarioDarknessCycles(t *testing.T) {
	f := fight{seconds: 12}
	f.gems.stats = map[string]float64{}
	v := &f.gems.night
	v.enabled = true
	v.pool.cap = 30
	v.passiveRegen = 3
	v.regen = 2
	v.critUntil = 4
	f.advanceDarkness(5)
	if v.pool.current != 23 {
		t.Fatal(v.pool)
	}
	f.now = 5
	f.advanceDarkness(10)
	if v.pool.current != 30 {
		t.Fatal(v.pool)
	}
	f.now = 10
	v.eclipse = true
	v.pool.current = 10
	v.gainFactor = 1
	v.next = 99
	v.rate = 1
	f.advanceDarkness(12)
	if v.pool.current != 14 {
		t.Fatal(v.pool)
	}
}

func TestScenarioBannerAndGlory(t *testing.T) {
	m := combatTestModel(map[string]float64{"baseBannerDuration": 4, "baseBannerMagnitude": 20, "initialGlory": 10, "baseGlory": 100, "baseKills": 2, "spentGlory": 10, "baseBannerCost": 10})
	c := clientScenario{m: m, s: map[string]float64{}, flags: native.Conditions{}, seconds: 10}
	c.mods.Add("BannerLingerSeconds", modifier.Base, 2, "tree.62455")
	c.mods.Add("GloryPerTick", modifier.Base, 3, "test")
	c.mods.Add("GloryPerKill", modifier.Base, 1, "test")
	c.mods.Add("BannerRefund", modifier.Base, 50, "test")
	c.charges()
	c.buffSeries()
	if c.s["GloryBalance"] != 17 || c.s["MeanBannerBonus"] != 0 || c.s["BannerGloryReturned"] != 0 {
		t.Fatal(c.s)
	}
	c.flags["usingBanner"] = true
	c.charges()
	c.buffSeries()
	if c.s["GloryBalance"] != 22 || c.s["MeanBannerBonus"] != 12 || c.s["MeanAllyBannerBonus"] != 8 {
		t.Fatal(c.s)
	}
}

func TestScenarioCullNeedsSource(t *testing.T) {
	m := combatTestModel(map[string]float64{"enemyMaxLife": 1000, "enemyCurrentLife": 300})
	c := clientScenario{m: m, s: map[string]float64{"FullDPS": 10, "FullHitDPS": 10}, flags: native.Conditions{"enemyMagic": true}, seconds: 10}
	c.mods.Add("CullThreshold", modifier.Increase, 40, "test")
	c.mods.Add("OfferingCull", modifier.Base, 1, "test")
	c.culling()
	c.targetHealth()
	if c.s["PotentialCullLifeThreshold"] != 280 || c.s["TargetLifeAfterRotation"] != 200 || c.s["CullLifeThreshold"] != 0 {
		t.Fatal(c.s)
	}
	c.mods.Add("StunCull", modifier.Base, 30, "tree.56997")
	c.culling()
	if c.s["CullLifeThreshold"] != 0 {
		t.Fatal(c.s)
	}
	c.flags["triggeredStun"] = true
	c.culling()
	c.targetHealth()
	if c.s["CullLifeThreshold"] != 280 || c.s["TargetLifeAfterRotation"] != 0 {
		t.Fatal(c.s)
	}
}

func TestScenarioWitherExpiresOnce(t *testing.T) {
	d := native.SkillDamage{Stats: map[string]float64{"ChaosAverage": 100}}
	d.Mods.Add("EntryWither", modifier.Base, 8, "tree.44373")
	d.Mods.Add("EntryWitherStack", modifier.Base, 1, "test")
	groups := []*damageGroup{{damage: d, rate: 1}, {damage: d, rate: 1}}
	for seconds, want := range map[float64]float64{2: 5, 8: 5, 10: 4, 20: 2} {
		_, _, common := contributions(groups, map[string]float64{"RotationSeconds": seconds})
		if common.WitheredTaken(0) != want || common.WitheredTaken(1) != 5 {
			t.Fatal(seconds, common)
		}
	}
}
