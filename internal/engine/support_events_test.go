package engine

import (
	"math"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func supportCase(t *testing.T, name string, config map[string]build.ConfigValue) calculation.Result {
	t.Helper()
	r := calculation.Result{Stats: map[string]float64{}}
	m := build.Model{Config: config}
	a := supportAction{r: &r, m: m, source: "gem.1.2"}
	for _, prefix := range []string{"Metadata/Items/Gem/SupportGem", "Metadata/Items/Gems/SupportGem"} {
		if a.apply(prefix+name, 1) {
			countEffects(&r, m)
			return r
		}
	}
	t.Fatalf("Нет полного правила для %s", name)
	return r
}

func TestTimedSupportCaps(t *testing.T) {
	r := supportCase(t, "InevitableCriticalTwo", map[string]build.ConfigValue{"critWaitSeconds": {Value: "8"}})
	checkValues(t, r, map[string]float64{"WaitingCritChanceIncreasePct": 200, "WaitingCritBonusMorePct": -50})
	r = supportCase(t, "BurgeonTwo", map[string]build.ConfigValue{"supportChannelSeconds": {Value: "2.9"}})
	checkValues(t, r, map[string]float64{"ChannelDamageMorePct": 40})
	r = supportCase(t, "BurgeonTwo", nil)
	if len(r.Issues) != 1 || r.Issues[0].Code != "missing" || r.Issues[0].Path != "config.supportChannelSeconds" {
		t.Fatal(r.Issues)
	}
}

func TestConditionalModifiers(t *testing.T) {
	for _, tc := range []struct {
		name, input, value, stat string
		want                     float64
	}{
		{"Longshot", "enemyDistance", "3.5", "Damage.attack", 100},
		{"Longshot", "enemyDistance", "5.25", "Damage.attack", 112.5},
		{"Longshot", "enemyDistance", "10", "Damage.attack", 125},
		{"ArakaalisLust", "targetPoisonStacks", "7", "Damage.hit", 140},
		{"Momentum", "actionTravel", "1.99", "Damage", 100},
		{"Momentum", "actionTravel", "2", "Damage", 140},
		{"RisingTempest", "elementsUsedEight", "2", "Damage.elemental", 124},
		{"Admixture", "enemyPoisoned", "true", "BleedMagnitude", 120},
		{"Admixture", "enemyBleeding", "true", "PoisonMagnitude", 120},
		{"TacatisIre", "currentRage", "15", "PoisonFaster", 130},
		{"FlukeTwo", "flukeHighPct", "0", "Damage", 60},
		{"FlukeTwo", "flukeHighPct", "50", "Damage", 110},
		{"FlukeTwo", "flukeHighPct", "100", "Damage", 160},
	} {
		r := supportCase(t, tc.name, map[string]build.ConfigValue{tc.input: {Value: tc.value}})
		key, tag, _ := strings.Cut(tc.stat, ".")
		if got := r.Modifiers.Resolve(key, modifier.Scope{tag: true}).Apply(100, modifier.Exact); math.Abs(got-tc.want) > 1e-8 {
			t.Errorf("%s %s → %g вместо %g", tc.name, tc.value, got, tc.want)
		}
	}
}

func TestSupportPaymentAndResources(t *testing.T) {
	r := supportCase(t, "Rageforged", nil)
	g := &damageGroup{}
	g.damage.Mods = r.Modifiers
	g.damage.Stats = map[string]float64{"ManaCost": 5}
	f := budget(build.Model{}, map[string]float64{"MaximumRage": 30, "InitialRage": 20})
	if f.pay(g) || f.rage.current != 20 {
		t.Fatal("При нехватке маны потрачена ярость")
	}
	f.mana.current = 15
	for i, want := range []float64{1.35, 1.35, 1} {
		if !f.pay(g) || math.Abs(g.supportFactor()-want) > 1e-8 {
			t.Fatalf("Применение %d, множитель %g", i, g.supportFactor())
		}
	}
	if g.support.charged != 2 || f.rage.spent != 20 || f.mana.spent != 15 {
		t.Fatal(g.support)
	}
}

func TestComboAndBlockedHitsReset(t *testing.T) {
	f := budget(build.Model{}, nil)
	r := supportCase(t, "ComboFinisher", nil)
	g := &damageGroup{}
	g.damage.Mods = r.Modifiers
	f.meleeHits = 5
	if f.pay(g) {
		t.Fatal("Слишком раннее завершение")
	}
	f.meleeHits = 6
	if !f.pay(g) || g.support.combo != 6 || f.pay(g) {
		t.Fatal(g.support)
	}
	f.meleeHits += 6
	if !f.pay(g) || g.support.combo != 12 {
		t.Fatal(g.support)
	}
	g = &damageGroup{}
	g.damage.Mods = supportCase(t, "AncestralAid", map[string]build.ConfigValue{"supportBlocks": {Value: "6"}}).Modifiers
	if !f.pay(g) || f.pay(g) {
		t.Fatal("Счётчик блоков должен сбрасываться после применения")
	}
}

func TestBuffIntervalsAndCapacity(t *testing.T) {
	f := budget(build.Model{Config: map[string]build.ConfigValue{"initialLife": {Value: "10"}}}, map[string]float64{
		"LifeUnreserved": 100, "TimeOfNeedInterval": 2, "TimeOfNeedHeal": 40, "BoonChargesPerSecond": .5, "ManaFlaskCapacity": 4,
	})
	f.passive.canRecover = true
	for _, at := range []float64{.5, 1.9, 2, 2, 3, 7, 10} {
		f.advance(at)
	}
	if f.pulse.count != 5 || f.pulse.restored != 90 || f.chargeFlask != 4 || f.life.current != 99 {
		t.Fatal(f.pulse, f.life.current)
	}
}

func TestWitheringPresenceExpiration(t *testing.T) {
	for _, tc := range []struct {
		sec, dist string
		stacks    float64
	}{{"1.99", "0", 0}, {"2", "0", 1}, {"6", "0", 3}, {"8", "0", 3}, {"8", "150", 0}} {
		m := build.Model{Config: map[string]build.ConfigValue{"presenceSeconds": {Value: tc.sec}, "presenceDistance": {Value: tc.dist}}}
		r := calculation.Result{Stats: map[string]float64{}}
		witherPresence(m, &r, 6, 2, "gem.1")
		if got := r.Stats["WitheringPresenceStacks"]; got != tc.stacks {
			t.Errorf("%v → %g", tc, got)
		}
	}
}

func TestReservationSupportOnBlink(t *testing.T) {
	w, m := supportModel(t)
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "incomingDuration": {Value: "4"}}
	for _, name := range []string{"Blink", "AlchemistsBoon"} {
		active := rotationGem("SkillGem"+name, 10)
		active.ID = "Metadata/Items/Gem/SkillGem" + name
		support := rotationGem("SupportGemCoolHeaded", 1)
		support.ID = "Metadata/Items/Gem/SupportGemCoolHeaded"
		test := m
		test.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{active, support}})
		r := modelResult(t, w, test)
		checkValues(t, r, map[string]float64{"IncomingIgniteSeconds": 2})
		if name == "Blink" && r.Stats["BlinkCooldown"] <= 0 {
			t.Fatal("Нет перезарядки Скачка")
		}
		test.Groups[len(test.Groups)-1].Gems[1].Enabled = false
		if _, ok := modelResult(t, w, test).Stats["IncomingIgniteSeconds"]; ok {
			t.Fatal("Отключённый камень повлиял на длительность поджога")
		}
	}
}
