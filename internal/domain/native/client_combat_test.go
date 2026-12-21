package native

import (
	"math"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestClientResistanceOutcomes(t *testing.T) {
	d := SkillDamage{Target: Target{Resist: map[string]float64{"Cold": 30, "Chaos": 30, "Fire": -30}}}
	d.Mods.Add("Penetration.elemental", modifier.Base, 40, "test")
	d.Mods.Add("InvertResistance", modifier.Base, 15, "test")
	// Пробитие обнуляет +30, но не сдвигает −30.
	for _, tc := range []struct {
		element string
		hit     bool
		want    float64
	}{
		{"Cold", true, 1.045}, {"Chaos", true, .70}, {"Fire", true, 1.255}, {"Cold", false, .70},
	} {
		if got := d.mitigation(tc.element, tc.hit); math.Abs(got-tc.want) > 1e-8 {
			t.Errorf("%+v — получено %g", tc, got)
		}
	}
}

func TestClientWarcryPower(t *testing.T) {
	tree, _ := official()
	n := Node{Position: 28613, passive: tree.Nodes[28613].passive}
	mods := n.effects(nil)
	if mods.Resolve("MinimumPower", nil).Base != 10 || n.ClientEffects[0].Stats["warcries_have_minimum_10_power"] != 20 {
		t.Fatal(n, mods)
	}
	if n.clientStat("warcries_have_minimum_10_power", 25, n.Lines[0], "test", nil, &mods) {
		t.Fatal("Новый параметр лиги обработан как старый")
	}
}

func TestClientPassiveInputs(t *testing.T) {
	tree, _ := official()
	for _, tc := range []struct {
		pos   int
		key   string
		flags Conditions
		value float64
	}{
		{11774, "LuckyHitChance", nil, 20}, {44566, "LuckyLightningChance", nil, 30},
		{60404, "LuckyHitChance", Conditions{"enemyHeavyStunned": true}, 100},
		{60404, "LuckyHitChance", Conditions{"enemyHeavyStunned": false}, 0},
		{2344, "InvertResistance", nil, 15}, {53683, "InstantReloadChance", nil, 30},
		{55982, "ImpalePerPoison", nil, 15}, {55982, "ImpalePerPoisonCap", nil, 45},
		{59263, "SwordSpeedPerKillCap", Conditions{"sword": true}, 20},
		{59263, "SwordSpeedPerKill", Conditions{"sword": false}, 0},
	} {
		n := Node{passive: tree.Nodes[tc.pos].passive, Position: tc.pos}
		if got := n.effects(tc.flags).Resolve(tc.key, nil).Base; got != tc.value {
			t.Errorf("Позиция %d, %s — получено %g вместо %g", tc.pos, tc.key, got, tc.value)
		}
	}
}

func TestClientSacredUnity(t *testing.T) {
	ids := []int{41401, 62743, 46070}
	for i, expected := range []float64{0, 0, 0, 8} {
		r, err := AllocatedWithConditions("Huntress", 2, ids[:i], nil, nil, Conditions{"bearNearby": true})
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Modifiers.Resolve("CompanionIntercept", nil).Base; got != expected || r.AscendancyPoints != i {
			t.Fatal(i, got, r.AscendancyPoints)
		}
		if got := r.Modifiers.Resolve("LifeRegenPct", nil).Base; got != expected/4 {
			t.Fatal(i, got)
		}
	}
}

func TestClientActivationCoverage(t *testing.T) {
	tree, _ := oracleTree()
	var count int
	tree.visitPassives(func(group string, pos int, variant string, p passive) {
		n := coverageNode(pos, p, nil)
		if n.pendingCount()+n.bonusCount() != 0 {
			t.Errorf("Не реализовано свойство %s %d %s", group, pos, variant)
		}
		if n.scenarioCount() > 0 {
			count++
		}
	})
	page, err := ListCoverage(CoverageQuery{Kind: "scenario"})
	if err != nil || page.Total != count || count == 0 {
		t.Fatal(count, page.Total, err)
	}
}

func TestClientWitherAndShock(t *testing.T) {
	s := map[string]float64{"ChaosAverage": 100, "HitDPS": 100, "DotDPS": 100, "Duration": 4}
	d := SkillDamage{Stats: s, DotType: "Fire", Target: Target{Shocked: true, Withered: 4}}
	d.Mods.Add("WitherOnHit", modifier.Base, 50, "test")
	d.Mods.Add("WitheredMagnitude", modifier.Increase, 20, "test")
	d.Mods.Add("TargetTaken", modifier.Base, 10, "test")
	d.Mods.Add("EntryWitherStack", modifier.Base, 1, "test")
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"ExpectedWitheredStacks": 6, "WitheredTakenPct": 36, "EffectiveHitDPS": 130, "EffectiveDotDPS": 166})
	d.Mods.Add("WitherHitsOnly", modifier.Base, 1, "test")
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"EffectiveHitDPS": 166, "EffectiveDotDPS": 0})
	d.Target.Withered = 0
	d.Calculate(1, s)
	expectStats(t, s, map[string]float64{"ExpectedWitheredStacks": 3})
	d.Calculate(10, s)
	expectStats(t, s, map[string]float64{"ExpectedWitheredStacks": 10})
}

// Контроль на всех строках клиента дополняет числовые примеры. Условное
// правило обязано выдавать модификатор при выполнении всех условий, и
// исчезать при выключении любого из них, в том числе отрицательного.
func TestClientRuleConditions(t *testing.T) {
	for _, rows := range clientStats {
		for line, stats := range rows {
			if len(stats) != 1 {
				continue
			}
			for key, raw := range stats {
				rule, ok := clientRules[key]
				if !ok {
					continue
				}
				checkRuleConditions(t, key, line, raw, rule)
			}
		}
	}
}

func checkRuleConditions(t *testing.T, key, line string, raw int, rule clientRule) {
	t.Helper()
	flags := Conditions{}
	for _, term := range strings.Fields(rule.when) {
		flag, negative := strings.CutPrefix(term, "!")
		flags[flag] = !negative
	}
	run := func() modifier.List {
		var mods modifier.List
		var n Node
		if !n.clientStat(key, raw, line, "test", flags, &mods) || len(n.Missing) > 0 {
			t.Errorf("%s — %v", key, n.Missing)
		}
		return mods
	}
	active := run()
	if len(active) == 0 || len(active) != len(strings.Fields(rule.stats)) {
		t.Errorf("Нет действия %s — %v", key, active)
	}
	for _, m := range active {
		if m.Stat == "" || m.Value == 0 || math.IsNaN(m.Value) || math.IsInf(m.Value, 0) {
			t.Errorf("%s — %+v", key, m)
		}
	}
	for flag, v := range flags {
		flags[flag] = !v
		if mods := run(); len(mods) > 0 {
			t.Errorf("%s без %s — %v", key, flag, mods)
		}
		flags[flag] = v
	}
}
