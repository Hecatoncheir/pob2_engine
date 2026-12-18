package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"testing"
)

func TestCryBloodWindows(t *testing.T) {
	c := cryEffects{base: 476, perRecent: 10, perCost: 150, unique: -50}
	for i, expected := range []float64{0, 100, 200, 300, 300} {
		at := float64(i) / 2
		if n := c.surcharge(at, 1000); n != expected {
			t.Fatal(i, n)
		}
		c.pay(at, expected)
	}
	if c.surcharge(5.5, 1000) != 100 || c.surcharge(6, 1000) != 0 {
		t.Fatal("Не истёк четырёхсекундный интервал")
	}
	f := fight{}
	f.gems.stats = map[string]float64{}
	f.gains.unique = true
	f.charges.enemyPower = 5
	g := damageGroup{}
	g.support.cry = c
	f.finishCry(&g)
	if f.gems.blood != 476*5*.5*(1+30*150/10000.0) {
		t.Fatal(f.gems.blood)
	}
}

func TestCryBloodAtSkillLevel(t *testing.T) {
	for _, name := range []string{"CorruptingCry", "CorruptingCryTwo", "CorruptingCryThree"} {
		id := "Metadata/Items/Gems/SupportGem" + name
		r := powerModel(t, "SeismicCry", id, map[string]string{"rotationSeconds": "1", "enemyPower": "5", "enemyUnique": "true"})
		base := 259.0
		if name == "CorruptingCryThree" {
			base = 476
		}
		checkValues(t, r, map[string]float64{"CorruptingCryBlood": base * 5 / 2, "CorruptingCryLifePaid": 0, "CorruptingCryTriggers": 1, "CorruptedBloodLossPerSecond": 0})
	}
}

func TestBattershoutConsumesOnce(t *testing.T) {
	for _, amount := range []string{"0", "1000"} {
		input := map[string]string{"enemyArmour": "1000", "enemyArmourBreak": amount, "enemyArmourBreakRemaining": "5", "enduranceChargeRate": "1"}
		r := powerModel(t, "SeismicCry", "Metadata/Items/Gem/SupportGemBattershout", input)
		if amount == "0" {
			if r.Stats["ArmourBreakConsumed"] != 0 || r.Stats["BattershoutArmourConsumed"] != 0 {
				t.Fatal("Взрыв без разрушенной брони")
			}
			continue
		}
		checkValues(t, r, map[string]float64{"BattershoutArmourConsumed": 1000, "ArmourBreakConsumed": 1, "Group1TriggeredBattershoutExplosionPlayerStrikes": 1, "FinalEnemyArmour": 1000})
	}
}

func TestForgeReadyAndGloryOnKill(t *testing.T) {
	f := fight{}
	g := &damageGroup{}
	g.support.forge = forgingStrike{gain: 3, interval: .5}
	f.gems.stats = map[string]float64{}
	f.gems.forge = forgePower{marked: true, until: 2}
	for _, f.now = range []float64{0, .4, .5, .75, 1, 1.5, 2} {
		f.forgeHit(g)
	}
	if f.gems.forge.stacks != 10 || f.forgeHit(g) {
		t.Fatal(f.gems.forge)
	}
	g.damage.Mods.Add("SupportKillGlory", modifier.Base, 2, "test")
	g.support.combat.need = 5
	f.conditional = []*damageGroup{g}
	for range 4 {
		f.killGlory()
	}
	if g.support.combat.current != 5 {
		t.Fatal(g.support.combat.current)
	}
}

func TestCryBloodBudget(t *testing.T) {
	run := func(rate string) float64 {
		r := powerModel(t, "SeismicCry", "Metadata/Items/Gems/SupportGemCorruptingCryThree", map[string]string{"enduranceChargeRate": rate})
		if r.Stats["CorruptingCryLifePaid"] != r.Stats["RotationLifeSpent"] || r.Stats["CorruptingCryLifePaid"] <= 0 || r.Stats["RotationLifeRemaining"] < 1 {
			t.Fatal(rate, r.Stats["CorruptingCryLifePaid"], r.Stats["RotationLifeRemaining"])
		}
		return r.Stats["ResourceMisses"]
	}
	if run("1") <= 0 || run("0.5") != 0 {
		t.Fatal("Не учтено истощение здоровья при частых применениях")
	}
}
