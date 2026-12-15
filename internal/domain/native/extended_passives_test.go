package native

import (
	"slices"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestPassiveEffectConditions(t *testing.T) {
	tree, err := official()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		pos       int
		key, stat string
		enabled   bool
		value     float64
	}{
		{3688, "triggeredRecently", "Damage", true, 40},
		{17282, "moving", "ManaRegenRate", false, 16},
		{45013, "twoHandStunRecently", "SkillArea", true, 20},
		{37509, "animalRecently", "Damage.attack", true, 15},
		{63037, "enemyIgnited", "Damage.hit", true, 30},
		{46024, "enemyShocked", "Damage.hit", true, 30},
		{20008, "enemyHeavyStunned", "Damage.projectile", true, 75},
		{19249, "hasTotem", "IncomingShockDuration", true, -50},
		{5108, "oneHanded", "AttackAilmentChance", true, 15},
	} {
		for _, state := range []Conditions{{}, {test.key: !test.enabled}, {test.key: test.enabled}} {
			n := Node{Position: test.pos, passive: tree.Nodes[test.pos].passive}
			mods := n.effects(state)
			yes, known := state[test.key]
			if n.Unknown != 0 || slices.Contains(n.Missing, test.key) == known {
				t.Errorf("Узел %d, условия %v, пропуски %v, неизвестно %d", test.pos, state, n.Missing, n.Unknown)
			}
			want := 0.
			if known && yes == test.enabled {
				want = test.value
			}
			got := 0.
			for _, mod := range mods {
				if mod.Stat == test.stat {
					got += mod.Value
				}
			}
			if got != want {
				t.Errorf("%d при %v получено %g вместо %g", test.pos, state, got, want)
			}
		}
	}
}

func TestSmallPassiveOrder(t *testing.T) {
	tree, err := official()
	if err != nil {
		t.Fatal(err)
	}
	for _, nodes := range [][]int{{30115, 3995}, {3995, 30115}} {
		r := Result{Stats: map[string]float64{}}
		if err := tree.apply(character{}, append([]int{0}, nodes...), nil, &r); err != nil {
			t.Fatal(err)
		}
		if got := r.Modifiers.Resolve("ReloadSpeed", nil).Increased; got != 22 {
			t.Errorf("Скорость перезарядки %v, порядок %v", got, nodes)
		}
	}
}

func TestLifeLeechEligibleDamage(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100, "ColdAverage": 200, "ChaosAverage": 100}}
	d.Mods.Add("PhysicalLifeLeech", modifier.Base, 10, "item")
	d.Mods.Add("PhysicalManaLeech", modifier.Base, 10, "item")
	leech := func(key string) float64 { return d.LeechHit(d.LeechSource(key, 0, true, false), 0) }
	if got := leech("Life"); got != 10 {
		t.Fatal(got)
	}
	d.Mods.Add("ElementalLifeLeech", modifier.Base, 1, "tree.3065")
	if life, mana := leech("Life"), leech("Mana"); life != 30 || mana != 10 {
		t.Fatal(life, mana)
	}
	d.Mods.Add("PhysicalManaLeech", modifier.Base, -10, "item")
	if got := leech("Mana"); got != 0 {
		t.Fatal(got)
	}
}

func TestCoverageUsesPositionAndKeepsBranchName(t *testing.T) {
	var c PassiveCoverage
	c.record(60287, "Mercenary3", passive{Unknown: 1, Lines: []string{
		"• +2 to Level of all Skills with a Strength requirement",
		"• +2 to Level of all Skills with a Dexterity requirement",
		"• +2 to Level of all Skills with an Intelligence requirement",
	}}, Conditions{})
	c.record(42, "Other", passive{Name: "Вариант", Unknown: 1, Lines: []string{"Неизвестный эффект"}}, Conditions{})
	if c.Recognized != 1 || c.Unknown != 1 || len(c.Examples) != 1 || c.Examples[0].Position != 42 || c.Examples[0].Variant != "Other" {
		t.Fatal(c)
	}
}

func TestInevitableCriticalBonus(t *testing.T) {
	for _, tc := range []struct{ chance, wantChance, bonus float64 }{
		{0, 0, 150}, {20, 100, 50}, {100, 100, 150},
	} {
		var mods modifier.List
		mods.Add("InevitableCritical", modifier.Base, 1, "tree.55135")
		mods.Add("CritChance", modifier.Base, tc.chance, "gem")
		mods.Add("CritBonus", modifier.Base, 150, "gem")
		chance, bonus := CriticalStats(mods, nil)
		if chance != tc.wantChance || bonus != tc.bonus {
			t.Fatal(tc, chance, bonus)
		}
		mods.Add("CritChanceFinal", modifier.Base, 25, "config")
		chance, bonus = CriticalStats(mods, nil)
		if chance != 25 || bonus != 150 {
			t.Fatal(chance, bonus)
		}
		mods.Add("CannotCrit", modifier.Base, 1, "test")
		if chance, _ := CriticalStats(mods, nil); chance != 0 {
			t.Fatal(chance)
		}
	}
}

func TestEntwinedOnlyFromAllocatedKeystone(t *testing.T) {
	const key = 11230
	const nearby = 1151
	for _, nodes := range [][]int{{key}, {EntwinedRealities}, {key, EntwinedRealities}} {
		path, err := Path("Druid", 1, nodes, nearby)
		if err != nil || (len(path) == 1) != (len(nodes) == 2) {
			t.Fatal(nodes, path, err)
		}
	}
	tree, _ := official()
	for _, id := range tree.entwined(key) {
		n := tree.Nodes[id]
		if n.Kind == "Keystone" || n.Branch != "" || tree.starts[id] {
			t.Fatal(id, n.Kind)
		}
	}
	v, err := Lookup("Druid", 1, nearby)
	if err != nil {
		t.Fatal(err)
	}
	route, err := HoverRouteFrom("Druid", 1, []int{key, EntwinedRealities}, v, map[int]bool{key: true}, 0)
	if err != nil || len(route.Nodes) <= 1 {
		t.Fatal(route, err)
	}
}

func TestChaosWeaveDoesNotConvertHits(t *testing.T) {
	tr, _ := official()
	for _, tc := range []struct {
		flag                  string
		fire, cold, lightning float64
	}{
		{"", 0, 0, 0}, {"chaosWeave1", 300, 0, 0}, {"chaosWeave2", 0, 300, 0}, {"chaosWeave3", 0, 0, 300}, {"chaosWeave4", 100, 100, 100},
	} {
		n := Node{Position: 3781, passive: tr.Nodes[3781].passive}
		d := SkillDamage{Mods: n.effects(Conditions{tc.flag: true}), Stats: map[string]float64{"ChaosAverage": 300, "HitChance": 100}, Target: Target{Threshold: 1000, HitsPerUse: 1}}
		if n.Unknown != 0 || (len(n.Missing) > 0) != (tc.flag == "") {
			t.Fatal(n)
		}
		if d.IgniteBase() != tc.fire || d.ColdBuildup() != tc.cold || d.ShockBase() != tc.lightning || d.LightningBuildup() != 0 {
			t.Fatal(tc, d)
		}
		if (d.FireStack() > 0) != (tc.fire > 0) || d.Calculate(1, nil).Hits != 300 {
			t.Fatal(tc, d)
		}
	}
}

func TestCultureAlternativesUseClientLines(t *testing.T) {
	tr, err := official()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{1718, 37, 49874} {
		vertex := tr.Nodes[id]
		n := Node{Position: id, passive: vertex.passive}
		n.effects(nil)
		if vertex.Parent != 34566 || n.Unknown != 0 {
			t.Fatal(id, vertex.Parent, n.Unknown)
		}
	}
	if err := tr.checkChoices([]int{34566, 1718, 37}); err == nil {
		t.Fatal("Одновременно выбраны две культуры")
	}
}

func TestVaalArtefactsLeechOnlyEligibleDamage(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100, "FireAverage": 100, "ColdAverage": 200}, Target: Target{Resist: map[string]float64{"Fire": 50}}}
	d.Mods.Add("PhysicalLifeLeech", modifier.Base, 10, "test")
	d.Mods.Add("PhysicalManaLeech", modifier.Base, 10, "test")
	d.Mods.Add("FireLifeLeech", modifier.Base, 1, "tree.1718")
	leech := func(name string) float64 { return d.LeechHit(d.LeechSource(name, 0, true, false), 0) }
	if leech("Life") != 15 || leech("Mana") != 10 {
		t.Fatal(leech("Life"), leech("Mana"))
	}
	d.Mods.Add("ElementalLifeLeech", modifier.Base, 1, "test")
	if leech("Life") != 35 {
		t.Fatal(leech("Life"))
	}
	d.Mods.Add("AggravateOnAttack", modifier.Base, 10, "tree.1718")
	if d.aggravatedFraction(0, 5) != 0 || d.aggravatedFraction(1, 5) <= 0 || d.aggravatedFraction(1, 5) >= d.aggravatedFraction(3, 5) {
		t.Fatal("Неверная частота усугубления")
	}
}

func TestMarakethColdIgnite(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"ColdAverage": 100, "FireAverage": 10}, Target: Target{Threshold: 1000}}
	base := d.FireStack()
	d.Mods.Add("ColdIgnite", modifier.Base, 1, "tree.37")
	if d.IgniteBase() != 110 || d.FireStack() <= base || d.Calculate(1, nil).Hits != 110 {
		t.Fatal(d)
	}
}

func TestCultureChoiceUsesParentPoint(t *testing.T) {
	tr, err := official()
	if err != nil {
		t.Fatal(err)
	}
	c, err := tr.character("Duelist", 1)
	if err != nil {
		t.Fatal(err)
	}
	parent := tr.Nodes[34566]
	for _, id := range []int{1718, 37, 49874} {
		var result Result
		result.count(parent)
		result.count(tr.Nodes[id])
		if result.AscendancyPoints != 1 || !tr.position(c, id).Free {
			t.Fatalf("Вариант %d и родитель должны стоить одно очко, получено %d", id, result.AscendancyPoints)
		}
		path, err := tr.route(c, []int{27144, 34566}, id)
		if err != nil || path.Points != 0 || !slices.Equal(path.Nodes, []int{id}) {
			t.Fatalf("Путь к варианту %d: %+v, %v", id, path, err)
		}
		full, err := tr.route(c, nil, id)
		if err != nil || full.Points != 4 {
			t.Fatalf("Путь от старта к %d: %+v, %v", id, full, err)
		}
	}
}
