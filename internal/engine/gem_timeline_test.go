package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestWitherRotationAndDamageType(t *testing.T) {
	w, m := rotationModel(t)
	a := rotationGem("SkillGemWither", 10)
	w.Gems = append(w.Gems, gem{ID: a.ID})
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "10"}}
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{a}}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 40, "WitherMeanStacks": 8.475, "RotationWitheredTakenPct": 50.85, "FullDPS": 0})
	if chaosMultiplier(1, 50, "Fire") != 1 || chaosMultiplier(1, 50, "Chaos") != 1.5 {
		t.Fatal("Увядание влияет только на хаос")
	}
	taken := addedWither(native.Contribution{}, clientmeta.Ailments().WitherLimit-1, r.Stats)
	if taken != 6 {
		t.Fatalf("При одном свободном месте получено %v", taken)
	}
}

func TestGemFullManaAndSigil(t *testing.T) {
	w, m := rotationModel(t)
	sigil := rotationGem("SkillGemSigilOfPower", 10)
	flare := rotationGem("SupportGemManaFlareTwo", 1)
	w.Gems = append(w.Gems, gem{ID: sigil.ID}, gem{ID: flare.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{sigil}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10), flare}}}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "5"}}
	inside := modelResult(t, w, m).Stats
	key := "Group2TriggeredManaFlareTwoPlayerTriggers"
	if inside[key] < 1 || inside["SigilSpellMorePct"] < 12 {
		t.Fatalf("Нет печати или вспышки при полной мане, %v / %v", inside["SigilSpellMorePct"], inside[key])
	}
	m.Config["outsideSigil"] = build.ConfigValue{Value: "true"}
	outside := modelResult(t, w, m).Stats
	if outside["FullDPS"] >= inside["FullDPS"] || outside["SigilSpellMorePct"] != 0 {
		t.Fatal("Положение вне печати не учитывается")
	}
	m.Config["initialMana"] = build.ConfigValue{Value: "100"}
	if modelResult(t, w, m).Stats[key] != 0 {
		t.Fatal("Вспышка сработала при неполной мане")
	}
}

func TestMaliceRequiresAnotherHit(t *testing.T) {
	f := fight{seconds: 10}
	s := map[string]float64{}
	f.gems.stats = s
	f.gems.initialFreeze = true
	f.gems.bloodCap = 40
	p := clientmeta.Actions("Metadata/Items/Gems/SupportGemSevirasMalice")[0].Root.Parts[0]
	v := &gemTrigger{id: malice, part: p, level: 1}
	g := &damageGroup{events: []*gemTrigger{v}}
	g.damage.Stats = map[string]float64{"FireAverage": 100, "HitChance": 100}
	f.consumeGemStates(g)
	f.consumeGemStates(g)
	if s["MaliceApplications"] != 1 || f.gems.blood != 40 {
		t.Fatal("Один эффект заморозки нельзя расходовать дважды", s)
	}
	g.events = nil
	g.damage.Stats["FireAverage"] = 25
	f.consumeGemStates(g)
	if f.gems.blood != 15 {
		t.Fatal("Потеря здоровья не должна превышать урон попадания")
	}
	f.consumeGemStates(g)
	f.gems.finish(10)
	if s["MaliceLifeLoss"] != 40 || s["CorruptedBloodLossPerSecond"] != 4 {
		t.Fatal(s)
	}
}

func TestSalvoAndRainCannotDuplicate(t *testing.T) {
	part := clientmeta.Actions("Metadata/Items/Gem/SkillGemFreezingSalvo")[0].Root.Parts[0]
	a := attackSeries{part: part, level: 1, volley: volleyState{initial: 10, fragments: 2}}
	n, k := a.salvo(0, 0)
	if n != 10 || k != 2 {
		t.Fatal(n, k)
	}
	n, k = a.salvo(.75, 0)
	if n != 1 || k != 0 {
		t.Fatal("Потраченные печати и фрагменты должны исчезать", n, k)
	}
	a.part = clientmeta.Actions("Metadata/Items/Gems/SkillGemRainOfArrows")[0].Root.Parts[0]
	f := fight{seconds: 10}
	g := &damageGroup{}
	f.queueAttack(scheduledAttack{hit: g, at: .1})
	f.launchRain(g, &a, 1)
	f.launchRain(g, &a, 1)
	if len(f.attacks) != 31 || f.attacks[0].rain {
		t.Fatal("Свежий дождь заменяет только свой предыдущий дождь")
	}
}

func TestStaticRefreshKeepsPulseClock(t *testing.T) {
	c := &eventTest{T: t, gemExample: gemExample{ID: "Metadata/Items/Gem/SupportGemStaticShocks"}, stats: map[string]float64{}}
	c.setup(1)
	clock := &c.f.gems
	clock.nearby = 1
	clock.openPulses(c.v, 0)
	clock.openPulses(c.v, .5)
	clock.emit(c.v, .65)
	if len(clock.pulses) != 1 || c.stats["StaticShockNearbyHits"] != 1 {
		t.Fatal("Обновление сбило ритм импульсов или создало дубликат")
	}
	clock.emit(c.v, 10)
	if c.stats["StaticShockNearbyHits"] != 6 {
		t.Fatal(c.stats)
	}
}

func TestLifeSigilExpiresBetweenResourceTicks(t *testing.T) {
	root := clientmeta.Actions("Metadata/Items/Gems/SkillGemSigilOfLife")[0].Root
	rite := &gemRite{id: root.ID, part: root.Parts[0], level: 10}
	f := fight{life: poolBudget{cap: 1000, current: 50}}
	f.gems.life.place(rite, 0, 100)
	f.gems.spend(.5, 35)
	f.gems.regenerate(&f, 10, 12)
	if math.Abs(f.life.current-69.5) > 1e-8 {
		t.Fatalf("Неверное восстановление при истечении печати %v", f.life.current)
	}
}

// Контрольная сумма из league version установленной версии 7.12.0.
// Повторное извлечение таблицы времени не должно менять прежний снимок.
func TestGemTimingPreviousRelease(t *testing.T) {
	const previous = "bd7169291ee9e2b8a486c9eb57d4ae72a0835a568d2d84cf76d0d391b57d5200"
	if formulaRevision("60") != previous || !previousSnapshot(previous) || revision() == previous {
		t.Fatal("Нарушена идентификация формул ревизии 60", formulaRevision("60"))
	}
}
