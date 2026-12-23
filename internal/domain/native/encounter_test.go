package native

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Фиксируем воспроизводимость оценки для клиента 27615557, а не точность
// относительно сервера. Для дробных результатов допускаем ошибку до 1e-8.
func expectStats(t *testing.T, got, want map[string]float64) {
	t.Helper()
	for key, v := range want {
		n, ok := got[key]
		if !ok || math.IsNaN(n) || math.Abs(v-n) > 1e-8 {
			t.Errorf("%s = %v (есть %v), ожидалось %v", key, n, ok, v)
		}
	}
}

func TestEncounterPlan(t *testing.T) {
	b, err := os.ReadFile("../../../testdata/native/defence.json")
	if err != nil {
		t.Fatal(err)
	}
	var p Plan
	if err = json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	r, err := Calculate(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if clientmeta.ClientBuild() != "27615557" || r.Status != "partial" || r.Tree != "1.0.1" {
		t.Fatal(r.Tree, r.Status)
	}
	expectStats(t, r.Derived, map[string]float64{
		"EnemyLevel": 24, "EnemyEvasion": 193, "EnemyAccuracy": 176,
		"Evasion": 800, "EvadeChance": 100 * 800.0 / (800 + 4*176),
		"EstimatedPhysicalReduction": 50, "EstimatedPhysicalHitTaken": 500,
		"AccuracyPenaltyPct": 45, "HitDPSBeforeAccuracy": 100, "HitDPS": r.Derived["EstimatedHitChance"],
	})
	p.Encounter.EnemyLevel = 101
	if _, err := Calculate(p, ""); err == nil {
		t.Fatal("Принят недоступный уровень")
	}
}

func passives(t *testing.T, c Conditions, ids ...int) *Result {
	t.Helper()
	r, err := AllocatedWithConditions("Ranger", 0, ids, nil, Base{Armour: 1000, Evasion: 993}.modifiers(), c)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestConditionsOnTree(t *testing.T) {
	for _, tc := range []struct {
		id              int
		flag            string
		armour, evasion float64
	}{
		{22811, "moving", 1000, 1400}, {29914, "surrounded", 1200, 1200}, {41935, "shapeshifted", 1400, 1000},
		{10772, "leeching", 1300, 1300}, {19156, "shieldRechargeStarted", 1000, 1500},
		{11027, "enduranceSpent", 1100, 1000},
	} {
		c := Conditions{tc.flag: true}
		active := passives(t, c, tc.id).Totals
		c[tc.flag] = false
		off := passives(t, c, tc.id).Totals
		if active.Armour != tc.armour || active.Evasion != tc.evasion || off.Evasion != 1000 || off.Armour != 1000 {
			t.Errorf("Узел %d — %+v, %+v", tc.id, active, off)
		}
	}
	for _, tc := range []struct {
		c    Conditions
		want float64
	}{{Conditions{}, 1000}, {Conditions{"hitRecently": false}, 2000}, {Conditions{"hitRecently": true}, 700}} {
		if r := passives(t, tc.c, 17955); r.Totals.Evasion != tc.want {
			t.Error(tc.c, r.Totals)
		}
	}
}

func TestRollAddsToPermanentBonus(t *testing.T) {
	on := passives(t, Conditions{"rolledRecently": true}, 20831)
	off := passives(t, Conditions{}, 20831)
	if on.Totals.Evasion != 1650 || off.Totals.Evasion != 1250 {
		t.Fatal(on.Totals, off.Totals)
	}
}

func TestEncounterLimits(t *testing.T) {
	r, err := AllocatedWithConditions("Mercenary", 1, []int{32637, 43431, 35477, 10824}, nil, nil, Conditions{})
	if err != nil {
		t.Fatal(err)
	}
	s := map[string]float64{"Evasion": 1000, "Armour": 1000, "Accuracy": 1000}
	e := Encounter{Distance: 9, PhysicalHit: 1}
	e.Apply(1, s, r.Modifiers)
	e.AttackChance(s, r.Modifiers)
	expectStats(t, s, map[string]float64{"DefendingArmour": 2000, "Deflection": 80, "EstimatedPhysicalReduction": 50, "EvadeChance": 50, "EnemyAccuracy": 3.2, "FireArmour": 100, "AccuracyPenaltyPct": 63, "EffectiveAccuracy": 370})
	e.Conditions = Conditions{"heavyStunned": true}
	e.Apply(90, s, r.Modifiers)
	expectStats(t, s, map[string]float64{"EnemyLevel": 90, "EvadeChance": 0, "EstimatedDeflectChance": 0})
	if avoidance(1e6, 0, 95) != 95 || physicalReduction(1e6, 1, 90) != 90 || avoidance(0, 0, 95) != 0 {
		t.Error("Не соблюдены пределы")
	}
}

func TestAccuracyAndCritical(t *testing.T) {
	r := passives(t, Conditions{}, 44017, 38969)
	s := map[string]float64{"Dex": 10, "Int": 24}
	Rates(10, s, &r.Modifiers)
	expectStats(t, s, map[string]float64{"Accuracy": 303})
	h := Hit{Min: 10, Max: 10, Seconds: 1, CritChance: 100, CritBonus: 100}
	h.appendTo(&r.Modifiers)
	d, err := Estimate("melee", "physical", r.Modifiers)
	if err != nil || d.CritChance != 0 || d.DPS != 10 {
		t.Fatal(d, err)
	}
}

func TestImpactWithConditions(t *testing.T) {
	c := Conditions{"sprinting": true}
	c.Expand()
	all, err := c.Impacts("Ranger", 0, nil, nil, "evasionPct", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range all {
		if v.ID == 22811 && v.Value == 40 {
			return
		}
	}
	t.Error("Вклад пути не учитывает движение")
}

func TestConditionalCoverage(t *testing.T) {
	tree, err := official()
	if err != nil {
		t.Fatal(err)
	}
	var main, asc, overrides bonusCoverage
	check := func(c *bonusCoverage, p passive) {
		n := Node{passive: p}
		n.additional()
		before := n.Unknown
		n.protection(Conditions{"hitRecently": true})
		if n.Unknown == before {
			return
		}
		c.lines += before - n.Unknown
		if n.Unknown > 0 {
			c.partial++
		} else {
			c.resolved++
		}
	}
	for _, v := range tree.Nodes {
		if v.Branch == "" {
			check(&main, v.passive)
		} else {
			check(&asc, v.passive)
		}
	}
	for _, c := range tree.Classes {
		for _, v := range c.Overrides {
			check(&overrides, v)
		}
		for _, b := range c.Branches {
			for _, v := range b.Overrides {
				check(&overrides, v)
			}
		}
	}
	if main != (bonusCoverage{889, 767, 38}) || asc != (bonusCoverage{204, 127, 12}) || overrides != (bonusCoverage{49, 41, 1}) {
		t.Error("Изменилось покрытие свойств защиты и условий")
	}
	t.Logf("Основное дерево %+v, восхождения %+v, замены %+v", main, asc, overrides)
}

func TestWeaponConditions(t *testing.T) {
	r := passives(t, Conditions{"twoHanded": true}, 14997)
	if r.Modifiers.Resolve("Damage", modifier.Scope{"attack": true}).Increased != 10 || r.Modifiers.Resolve("Damage", modifier.Scope{"spell": true}).Increased != 0 {
		t.Fatal(r.Modifiers)
	}
}

func TestLuckyDeflection(t *testing.T) {
	r := passives(t, Conditions{}, 19288, 43431)
	e := Encounter{}
	stats := map[string]float64{"Evasion": 1000}
	e.Apply(1, stats, r.Modifiers)
	evade := 1000.0 / (1000 + 4*32)
	deflect := 80.0 / (80 + 4*32)
	expectStats(t, stats, map[string]float64{"EvadeChance": 100 * evade * evade, "EstimatedDeflectChance": 100 * deflect * (2 - deflect), "DeflectedDamagePrevented": 40})
}

func TestUnknownConditionRemainsVisible(t *testing.T) {
	c := Conditions{"moving": true}
	n := Node{Position: 123, passive: passive{Unknown: 2, Lines: []string{
		"40% increased Evasion Rating while moving", "20% increased Armour while moving if you have a Shield",
	}}}
	mods := n.protection(c)
	if len(mods) != 1 || mods[0].Source != "tree.123" || n.Unknown != 1 {
		t.Fatal(mods, n.Unknown)
	}
}

func TestMissingPassiveConditions(t *testing.T) {
	for _, tc := range []struct {
		c    Conditions
		want int
	}{
		{Conditions{}, 3},
		{Conditions{"hitRecently": false, "fullEnergyShield": false, "hasEnergyShield": false}, 0},
		{Conditions{"hitRecently": true, "fullEnergyShield": true, "hasEnergyShield": true}, 0},
	} {
		r := passives(t, tc.c, 53941, 11838)
		count := 0
		for _, n := range r.Nodes {
			count += len(n.Missing)
		}
		if count != tc.want {
			t.Errorf("%v — пропущено %d, ожидалось %d", tc.c, count, tc.want)
		}
	}
}

func TestCooldownLineIsAppliedOnce(t *testing.T) {
	n := Node{Position: 58418, Unknown: 2, Lines: []string{"Non-Instant Skills with Cooldowns have +1 Cooldown Use", "30% increased Cooldown Recovery Rate"}}
	mods := n.effects(Conditions{"linkedHazard": true})
	if mods.Resolve("CooldownRecovery", nil).Increased != 30 || mods.Resolve("ExtraCooldownUses", nil).Base != 1 || n.Unknown != 0 {
		t.Fatal(mods)
	}
}

func TestPowerIncludesNeutralTargetReachedViaEvasion(t *testing.T) {
	impacts, err := (Conditions{}).Impacts("Ranger", 0, nil, nil, "evasionPct", 12)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, it := range impacts {
		if it.Value != 0 {
			continue
		}
		if it.Total == 0 || it.Distance < 2 || it.Taken {
			t.Fatalf("Пустой маршрут %+v", it)
		}
		found = true
	}
	if !found {
		t.Fatal("Не найден путь через узел уклонения")
	}
}

func TestReadyStanceAndSpear(t *testing.T) {
	active := passives(t, Conditions{"readyStanceRecently": true, "spear": true}, 3516, 9240)
	off := passives(t, Conditions{"readyStanceRecently": false, "spear": false}, 3516, 9240)
	attack := modifier.Scope{"attack": true}
	if active.Modifiers.Resolve("Damage", attack).Increased != 27 || active.Modifiers.Resolve("Damage", nil).Increased != 15 || off.Modifiers.Resolve("Damage", attack).Increased != 0 {
		t.Fatal(active.Modifiers, off.Modifiers)
	}
}
