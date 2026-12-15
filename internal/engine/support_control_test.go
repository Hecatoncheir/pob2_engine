package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func controlGroup(t *testing.T, name string, values map[string]build.ConfigValue) *damageGroup {
	t.Helper()
	r := supportCase(t, name, values)
	return &damageGroup{index: 1, damage: native.SkillDamage{Stats: r.Stats, Mods: r.Modifiers}}
}

func TestSupportCullOnceAndBeforeHit(t *testing.T) {
	for _, tc := range []struct {
		rank, life string
		ok         bool
	}{
		{"enemyMagic", "1", false}, {"enemyRare", "12", true}, {"enemyRare", "13", false}, {"enemyUnique", "6", true}, {"enemyUnique", "7", false}, {"enemyUnique", "0", false},
	} {
		g := controlGroup(t, "CullingStrikeTwo", map[string]build.ConfigValue{tc.rank: {Value: "true"}, "enemyLifePct": {Value: tc.life}})
		g.damage.Stats["Mana"] = 100
		g.damage.Mods.Add("RecoverManaCull", modifier.Base, 12, "test")
		f := fight{mana: poolBudget{cap: 100}}
		f.cullingHit(g)
		f.cullingHit(g)
		if f.culled != tc.ok || tc.ok && f.mana.current != 12 {
			t.Errorf("%+v, мана %g", tc, f.mana.current)
		}
	}
}

func TestFreezeCannotBeSpentTwice(t *testing.T) {
	g := controlGroup(t, "BitingFrostTwo", map[string]build.ConfigValue{"enemyFrozen": {Value: "true"}})
	f := fight{now: 1, seconds: 10}
	if f.consumeFreezeForDamage(g) != 1.4 || f.consumeFreezeForDamage(g) != 1 || !f.hazards.chilled {
		t.Fatal(g.support)
	}
	f.frost = frostMeter{until: 6, uptime: 5}
	f.now = 2
	if f.consumeFreezeForDamage(g) != 1.4 || f.frost.uptime != 1 || f.frost.until != 2 {
		t.Fatal(f.frost)
	}
}

func TestSupportExposureDoesNotMutateOrStack(t *testing.T) {
	d := native.SkillDamage{Target: native.Target{Resist: map[string]float64{"Cold": 60, "Fire": 10}, ExposurePct: 15}}
	var e supportExposure
	e.add(1, 8000, 1, "Cold")
	e.add(2, 8000, 1, "Cold")
	hit := e.apply(3, d)
	if hit.Target.Resist["Cold"] != 45 || hit.Target.Resist["Fire"] != 10 || d.Target.Resist["Cold"] != 60 {
		t.Fatal(hit.Target.Resist)
	}
	if got := e.apply(10, d).Target.Resist["Cold"]; got != 60 {
		t.Fatal(got)
	}
}

func TestTrapBoundaryFindsFirstReadyGroup(t *testing.T) {
	h := hazardState{pending: []placedTrap{{armed: 1, expires: 9, manual: true}, {armed: 7, expires: 10}, {armed: 3, expires: 4}}}
	if got := h.trapBoundary(12); got != 3 {
		t.Fatal(got)
	}
	f := fight{now: 4, hazards: h}
	f.checkTraps(false)
	if len(f.hazards.pending) != 2 || f.hazards.expired != 1 {
		t.Fatal(f.hazards)
	}
}

func TestOnlySuccessfulPaymentTakesCurrentPools(t *testing.T) {
	g := controlGroup(t, "AtzirisImpatience", nil)
	g.damage.Stats["ManaCost"] = 20
	g.damage.Stats["EnergyShield"] = 80
	f := fight{mana: poolBudget{current: 10}, life: poolBudget{current: 99}}
	if f.pay(g) || f.life.current != 99 || f.poolShieldLoss != 0 {
		t.Fatal("Неоплаченное действие изменило ресурсы")
	}
	f.mana.current = 100
	if !f.pay(g) || f.mana.current != 60 || f.life.current != 74 || f.poolShieldLoss != 20 {
		t.Fatal(f.mana, f.life, f.poolShieldLoss)
	}
	if !f.pay(g) || f.mana.current != 30 || f.life.current != 56 || f.poolShieldLoss != 35 {
		t.Fatal(f.mana, f.life, f.poolShieldLoss)
	}
	if f.mana.spent != 40 || f.mana.lost != 30 {
		t.Fatal("Потери включены в стоимость умения")
	}
}

func TestSupportSurgeThresholdAcrossPayments(t *testing.T) {
	g := controlGroup(t, "ArcaneSurge", nil)
	g.damage.Stats["Mana"] = 100
	f := fight{now: 1}
	f.manaSurge(g, 39)
	if g.support.surges > 0 {
		t.Fatal("Слишком раннее усиление")
	}
	f.manaSurge(g, 5)
	if math.Abs(g.support.surgeMana-4) > 1e-7 || f.passive.surge.probability(8) != 1 || f.passive.surge.probability(9) != 0 {
		t.Fatal(g.support)
	}
}

func TestTimeOfNeedCleansesOnlyActiveElements(t *testing.T) {
	for _, tc := range []struct {
		at                       string
		seconds, want, remaining float64
	}{
		{"1.5", 5, .5, 0}, {"2", 5, 2, 0}, {"4", 5, 9, 2},
	} {
		c := clientScenario{m: build.Model{Config: map[string]build.ConfigValue{"incomingEffectAt": {Value: tc.at}}}, seconds: tc.seconds,
			s: map[string]float64{"TimeOfNeedInterval": 2, "IncomingShockDuration": 9, "IncomingBleedDuration": 9, "IncomingPoisonDuration": 9, "RemainingCurses": 2}}
		c.timeOfNeed()
		if c.s["IncomingShockDuration"] != tc.want || c.s["RemainingCurses"] != tc.remaining || c.s["IncomingPoisonDuration"] != 9 || c.s["IncomingBleedDuration"] != 9 {
			t.Fatal(tc, c.s)
		}
	}
}

func TestMaliceExpiresIndividualStacks(t *testing.T) {
	s := map[string]float64{"MaliceInterval": .5, "MaliceDuration": 2}
	for at, want := range map[float64]float64{0: 2, .5: 3, 2: 6, 2.5: 6, 8: 4} {
		if got := presenceWeakness(s, at, 2); got != want {
			t.Errorf("Время %g, получено %g, ожидалось %g", at, got, want)
		}
	}
}

func TestSeismicCryUsesPowerAndRequiresStun(t *testing.T) {
	g := &damageGroup{}
	g.damage.Stats = map[string]float64{"CryPowerStep": 10, "CryPowerLimit": 50, "CryAftershocks": 1}
	f := fight{cry: seismicCry{power: 100}}
	f.seismicWaves(g, 1)
	if f.cry.remaining != 0 {
		t.Fatal("Нельзя усилить удар без оглушения")
	}
	f.cry.eligible = true
	f.seismicWaves(g, 1)
	if f.cry.remaining != 5 {
		t.Fatal(f.cry)
	}
	f.cry.power = 3
	f.seismicWaves(g, 1)
	if f.cry.remaining != 1 {
		t.Fatal(f.cry)
	}
}

func TestTempestFlurryCadence(t *testing.T) {
	attack := clientmeta.Actions("Metadata/Items/Gems/SkillGemTempestFlurry")
	if len(attack) == 0 {
		attack = clientmeta.Actions("Metadata/Items/Gem/SkillGemTempestFlurry")
	}
	parts := attack[0].Root.Parts
	a := attackSeries{other: parts[1], final: parts[2]}
	for n, want := range []float64{1, 1, .65, .55, 1} {
		if got := a.tempestTime(n); math.Abs(got-want) > 1e-9 {
			t.Fatal(n, got)
		}
	}
}

func TestBarkskinArmourInDefence(t *testing.T) {
	w, m := supportModel(t)
	w.Items[0].ID = "Metadata/Items/Armours/Helmets/FourHelmetStrDex1"
	m.Items = []build.Item{{ID: 1, Raw: "Brimmed Helm"}, {ID: 2, Raw: "Lazuli Ring\n20% increased Armour"}}
	w.Items = append(w.Items, baseItem{Name: "Lazuli Ring", Slots: []string{"Ring 1"}})
	m.Slots = map[string]int{"Helmet": 1, "Ring 1": 2}
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "barkskinShieldLoss": {Value: "500"}}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gem/SkillGemBarkskin", Level: 10, Enabled: true}}})
	// Предел даёт шлем. Прибавка от кольца применяется ко всей броне один раз.
	checkValues(t, modelResult(t, w, m), map[string]float64{"BarkskinArmour": 26, "ArmourBase": 52, "Armour": 62, "DefendingArmour": 62})
	m.Config["barkskinShieldLoss"] = build.ConfigValue{Value: "10"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"BarkskinArmour": 5, "ArmourBase": 31, "Armour": 37})
	m.Groups[1].Enabled = false
	checkValues(t, modelResult(t, w, m), map[string]float64{"ArmourBase": 26, "Armour": 31})
}

func TestMaladySwapsChanceFromSkill(t *testing.T) {
	w, m := maceBuild(t)
	w.Items[0] = baseItem{Name: "Hardwood Spear", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSpears/FourSpear1", Weapon: [4]int{5, 9, 625, 500}}}
	m.Items[0].Raw = "Hardwood Spear"
	m.Config = map[string]build.ConfigValue{"hitChance": {Value: "100"}}
	main := build.Gem{ID: "Metadata/Items/Gem/SkillGemRake", Level: 10, Enabled: true}
	support := build.Gem{ID: "Metadata/Items/Gem/SupportGemMalady", Level: 1, Enabled: true}
	w.Gems = []gem{{ID: main.ID}, {ID: support.ID, Support: true}}
	m.Groups[0].Gems = []build.Gem{main, support}
	checkValues(t, modelResult(t, w, m), map[string]float64{"BleedChancePerAttempt": 0, "PoisonChancePerAttempt": 100})
	m.Groups[0].Gems[1].Enabled = false
	checkValues(t, modelResult(t, w, m), map[string]float64{"BleedChancePerAttempt": 100, "PoisonChancePerAttempt": 0})
}
