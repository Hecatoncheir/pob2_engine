package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestSpellsPaidWithLife(t *testing.T) {
	for _, spell := range []bool{false, true} {
		r := calculation.Result{Stats: map[string]float64{"BaseManaCost": 100, "ManaCost": 100}}
		r.Modifiers.Add("SpellLifeInstead", modifier.Base, 15, "tree.4623")
		r.Modifiers.Add("ManaCost", modifier.Increase, 10, "tree.50562")
		r.Modifiers.Add("LifeSpellDamage", modifier.Increase, 6, "tree.48530")
		gem := rotationGem("SkillGemFireball", 10)
		if !spell {
			gem.ID = "Metadata/Items/Gem/SkillGemCullTheWeak"
		}
		applyActiveSkillScope(&r, gem)
		applyManaBonuses(&r)
		mana, life, damage := 110., 0., 0.
		if spell {
			mana, life, damage = 93, 16, 6
		}
		if r.Stats["ManaCost"] != mana || r.Stats["LifeCost"] != life || r.Modifiers.Resolve("Damage", modifier.Scope{"spell": true}).Increased != damage {
			t.Fatal(spell, r.Stats, r.Modifiers)
		}
	}
}

func TestPowerSpellConsumesOnce(t *testing.T) {
	g := damageGroup{id: rotationGem("SkillGemFireball", 10).ID}
	c := chargeSet{}
	c.pools[power].current = 2
	g.damage.Mods.Add("PowerSpellMore", modifier.Base, 40, "tree.2516")
	if c.plan(&g).factor != 1.4 || c.pools[power].current != 1 {
		t.Fatal(c.pools[power])
	}
	g.charge.Kind = "repeat"
	if c.plan(&g).factor != 1 || c.pools[power].spent != 2 {
		t.Fatal(c.pools[power])
	}
	g.charge.Kind = ""
	if c.plan(&g).factor != 1 || c.pools[power].current != 0 {
		t.Fatal(c.pools[power])
	}
}

func TestStonefistLifeAndMana(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"Life": 100, "LifeUnreserved": 100, "Mana": 100}}
	for _, entry := range []struct {
		key   string
		value float64
	}{{"LifeBonus", 12}, {"ManaBonus", 14}} {
		v, ok := transformGlove(modifier.Modifier{Stat: entry.key, Kind: modifier.Base, Value: entry.value})
		if !ok {
			t.Fatal(entry)
		}
		r.Modifiers = append(r.Modifiers, v)
	}
	if _, ok := transformGlove(modifier.Modifier{Stat: "LifeBonus", Kind: modifier.Base, Value: 5}); ok {
		t.Fatal("Нет диапазона клиента для +5")
	}
	stonefistEffects(build.Model{}, &r, 100)
	if r.Modifiers.Resolve("DamageTaken", nil).Known {
		t.Fatal(r.Modifiers)
	}
	stonefistEffects(build.Model{Config: map[string]build.ConfigValue{"initialLife": {Value: "35"}}}, &r, 35)
	if r.Modifiers.Resolve("DamageTaken", nil).MoreFactor != .95 || r.Modifiers.Resolve("Damage", modifier.Scope{"attack": true}).MoreFactor != 1.11 {
		t.Fatal(r.Modifiers)
	}
}

func TestShieldStunReplacesLife(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"Life": 500, "EnergyShield": 1000}}
	r.Modifiers.Add("StunBaseShield", modifier.Base, 30, "tree.12661")
	r.Modifiers.Add("ShieldToStun", modifier.Base, 10, "item")
	shieldThresholds(&r)
	if r.Stats["StunThreshold"] != 400 {
		t.Fatal(r.Stats)
	}
}

func TestFullManaRecheckedForNextSpell(t *testing.T) {
	g := damageGroup{id: rotationGem("SkillGemFireball", 10).ID}
	g.damage.Stats = map[string]float64{"Speed": 1.32, "FullManaCastSpeedPct": 12, "CastSpeedWithoutFullMana": 20, "InitiallyFullMana": 1, "Mana": 100}
	f := fight{}
	f.mana.current = 100
	if math.Abs(f.castTime(&g)-1/1.32) > 1e-8 {
		t.Fatal(f.castTime(&g))
	}
	f.mana.current = 60
	if math.Abs(f.castTime(&g)-1/1.2) > 1e-8 {
		t.Fatal(f.castTime(&g))
	}
}

func TestVampiricHitsShareInterval(t *testing.T) {
	original := native.SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100, "FireAverage": 40, "AverageDamage": 140}}
	original.Mods.Add("VampiricInterval", modifier.Base, 6, "tree.46444")
	g := damageGroup{id: "Metadata/Items/Gem/SkillGemCullTheWeak", damage: original}
	f := fight{}
	if !f.vampiricBoost(&g, 1) || g.damage.Stats["PhysicalAverage"] != 130 || g.damage.Stats["FireAverage"] != 40 {
		t.Fatal(g.damage)
	}
	g.damage = original
	f.now = 5
	if f.vampiricBoost(&g, 1) || original.Stats["PhysicalAverage"] != 100 {
		t.Fatal(g.damage)
	}
	g.weight, g.strikes = 2, 2
	if g.meanDamage().Stats["PhysicalAverage"] != 115 {
		t.Fatal(g.meanDamage())
	}
	f.now = 6
	if !f.vampiricBoost(&g, 1) {
		t.Fatal("Усиление не восстановилось")
	}
}

func TestImplantedSkillsOnlyMatchingRequirement(t *testing.T) {
	m := build.Model{Nodes: []int{60287}, Groups: []build.Group{{Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}}}
	r := calculation.Result{Stats: map[string]float64{}}
	for _, v := range []struct {
		attr string
		want int
	}{{"1", 10}, {"3", 12}} {
		m.Config = map[string]build.ConfigValue{"implantedAttribute": {Value: v.attr}}
		result := withSkillQuality(m, &r)
		if result.Groups[0].Gems[0].Level != v.want || m.Groups[0].Gems[0].Level != 10 {
			t.Fatal(m.Groups, result.Groups)
		}
	}
}

func TestShiftWindows(t *testing.T) {
	for _, v := range []struct {
		duration, elapsed string
		surge             bool
		damage            float64
	}{{"7", "0", false, 70}, {"8", "7.9", true, 80}, {"10", "8", false, 0}, {"12", "0", true, 80}} {
		r := calculation.Result{Stats: map[string]float64{}}
		r.Modifiers.Add("SurgeAfterShift", modifier.Base, 8, "tree.29881")
		r.Modifiers.Add("SpellPerShiftSecond", modifier.Increase, 10, "tree.52618")
		m := build.Model{Config: map[string]build.ConfigValue{"shiftDuration": {Value: v.duration}, "humanElapsed": {Value: v.elapsed}}}
		shiftBonuses(m, &r)
		if r.Modifiers.Resolve("ArcaneSurge", nil).Known != v.surge || r.Modifiers.Resolve("Damage", modifier.Scope{"spell": true}).Increased != v.damage {
			t.Fatal(v, r.Modifiers)
		}
	}
}

func TestFocusBonusesOnlyOnCalculationCopy(t *testing.T) {
	item := equipment{}
	item.definition.ID = "Metadata/Items/Armours/Focii/FourFocus1"
	item.mods.Add("EnergyShield", modifier.Base, 21, "base")
	item.mods.Add("ManaBonus", modifier.Base, 27, "line.2")
	m := build.Model{Nodes: []int{20701}}
	if !equippedFocus(m, item) || equippedFocus(build.Model{}, item) {
		t.Fatal("Не проверен выбор узла для фокуса")
	}
	copy := item
	reduceFocus(&copy)
	if copy.mods[0].Value != 21 || copy.mods[1].Value != 13 || item.mods[1].Value != 27 {
		t.Fatal(copy.mods, item.mods)
	}
}

func TestAftershockOnlyManualSlam(t *testing.T) {
	for _, v := range []struct {
		id        string
		triggered bool
		want      float64
	}{
		{"Metadata/Items/Gem/SkillGemAnchorDrop", false, 35},
		{"Metadata/Items/Gem/SkillGemAnchorDrop", true, 0},
		{"Metadata/Items/Gem/SkillGemFireball", false, 0},
	} {
		r := calculation.Result{Stats: map[string]float64{}}
		r.Modifiers.Add("ManualSlamAftershock", modifier.Base, 35, "tree.42275")
		if v.triggered {
			r.Modifiers.Add("Triggered", modifier.Base, 1, "trigger")
		}
		applySkillScope(&r, build.Gem{ID: v.id})
		if got := r.Modifiers.Resolve("AftershockChance", nil).Base; got != v.want {
			t.Fatal(v, got)
		}
	}
}

func TestColdGainDoesNotConvertExtraDamageAgain(t *testing.T) {
	var mods modifier.List
	mods.Add("LightningFromCold", modifier.Base, 6, "tree.23907")
	mods.Add("LightningAsCold", modifier.Base, 20, "item")
	g := damageGains(mods)
	if g.extra("Lightning", 150, 0, 50, 100) != 6 || g.extra("Cold", 150, 0, 50, 100) != 10 {
		t.Fatal(g)
	}
}

func TestStormLevelWithoutGroup(t *testing.T) {
	w, m := stormModel(t)
	m.Config["critChance"] = build.ConfigValue{Value: "100"}
	m.Config["elementalStormLevel"] = build.ConfigValue{Value: "18"}
	full := modelResult(t, w, m)
	if full.Stats["ElementalStormLevel"] != 1 {
		t.Fatal("Указанный в группе уровень потерян")
	}
	m.Groups = append(m.Groups[:3], m.Groups[4:]...)
	r := modelResult(t, w, m)
	if r.Stats["ElementalStormLevel"] != 18 || r.Stats["ElementalStormDPS"] <= 0 {
		t.Fatal(r.Issues, r.Stats["ElementalStormDPS"])
	}
	delete(m.Config, "elementalStormLevel")
	r = modelResult(t, w, m)
	for _, issue := range r.Issues {
		if issue.Code == "missing" && issue.Path == "rotation.storm" {
			return
		}
	}
	t.Fatal(r.Issues)
}

func TestRageBudgetAndRecovery(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"currentRage": {Value: "5"}}}
	r := calculation.Result{Stats: map[string]float64{"ManaUnreserved": 12}}
	for key, value := range map[string]float64{"RageCost": 5, "MaxRageBonus": 7, "RageRegenPct": 6, "ManaToRageRegen": 1, "NoRageLoss": 1} {
		r.Modifiers.Add(key, modifier.Base, value, "tree.35762")
	}
	r.Modifiers.Add("ManaRegenRate", modifier.Increase, 50, "test")
	r.Modifiers.Add("ManaRegenRate", modifier.More, 100, "test")
	passiveStats(&r)
	chosenPassives(m, &r)
	f := budget(m, r.Stats)
	g := damageGroup{damage: native.SkillDamage{Stats: map[string]float64{"ManaCost": 5, "InitialRage": 5}}}
	if f.rage.cap != 37 || math.Abs(f.rage.regen-3.33) > 1e-8 || !f.pay(&g) || f.pay(&g) || f.mana.current != 7 {
		t.Fatal(f.rage, f.mana)
	}
	f.advance(2)
	if !f.pay(&g) || f.rage.spent != 10 || f.rageMisses != 1 {
		t.Fatal(f.rage)
	}
	f.advance(20)
	if f.rage.current != 37 || f.pay(&g) || f.rage.current != 37 {
		t.Fatal(f.rage)
	}
}

func TestLifeLeechOverflow(t *testing.T) {
	p := poolBudget{cap: 99, current: 99, regen: 20}
	p.overflow = 50
	p.addLeech(0, 100, native.LeechSource{Speed: 1})
	p.refill(0, 20)
	if p.current != 119 || p.generated != 20 || p.restored != 20 {
		t.Fatal(p)
	}
	p.addLeech(20, 300, native.LeechSource{Speed: 1})
	p.refill(20, 40)
	if p.current != 149 || p.restored != 50 {
		t.Fatal(p)
	}
	p.spend(60)
	p.refill(40, 50)
	if p.current != 99 {
		t.Fatal("Обычная регенерация перешла за максимум", p)
	}
}

func TestDeflectStyleCharges(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"deflectedRecently": {Value: "false"}, "incomingInterval": {Value: "1.5"}}}
	r := calculation.Result{Stats: map[string]float64{"FreshDeflect": 1, "LifeUnreserved": 1000, "EstimatedHitTaken": 100, "DeflectedDamagePrevented": 40, "DefenceRollFactor": 1}}
	chosenPassives(m, &r)
	c := chargeSet{}
	c.setup(m, &r, nil)
	c.advance(5.9)
	if c.pools[frenzy].gained != 1 {
		t.Fatal(c.pools[frenzy])
	}
	c.advance(6)
	if c.pools[frenzy].gained != 2 {
		t.Fatal(c.pools[frenzy])
	}
	p := defenceSeries{life: 1000}
	p.takeHits(r.Stats, 1.5, 6)
	if p.life != 680 || r.Stats["StyleDeflections"] != 2 {
		t.Fatal(p.life, r.Stats)
	}
}

func TestChoiceValidationAndRageDeferral(t *testing.T) {
	for _, key := range []string{"chaosWeave", "defensiveStyle", "elementalStormLevel", "expressionLevel", "cascadeOverlap"} {
		e := native.Encounter{Conditions: native.Conditions{}}
		field := encounterField{key: key, kind: "integer"}
		for _, bad := range []string{"1.5", "-1", "41"} {
			if readField(&e, field, bad) {
				t.Fatal(key, bad)
			}
		}
		if !readField(&e, field, "1") {
			t.Fatal(key)
		}
	}
	r := calculation.Result{Stats: map[string]float64{"RageDeferral": 1}}
	chosenPassives(build.Model{Config: map[string]build.ConfigValue{"currentRage": {Value: "20"}}}, &r)
	p := defenceSeries{life: 1000}
	if p.deferLife(100, r.Stats) != 90 || r.Stats["DeferredLifeSeconds"] != 4 {
		t.Fatal(r.Stats)
	}
	if math.Abs(r.Modifiers.Resolve("Damage", modifier.Scope{"attack": true}).Apply(100, modifier.Exact)-114) > 1e-9 {
		t.Fatal(r.Modifiers)
	}
}

func TestExpressionOnlyMeleeAndSharedCooldown(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"expressionLevel": {Value: "16"}}}
	r := calculation.Result{Stats: map[string]float64{"ElementalExpression": 1, "Str": 2, "Int": 1, "Dex": 1}}
	e := expressionState{}
	e.setup(m, &r)
	g := damageGroup{id: "Metadata/Items/Gems/SkillGemLightningArrow", damage: native.SkillDamage{Stats: map[string]float64{"WeaponPhysicalMax": 100, "WeaponPhysicalMin": 100, "HitChance": 100, "CritChance": 100}}}
	e.trigger(0, &g)
	if e.eligible || e.casts != 0 {
		t.Fatal(e)
	}
	g.id = "Metadata/Items/Gem/SkillGemGuillotineDrop"
	e.trigger(0, &g)
	e.trigger(.1, &g)
	e.trigger(.25, &g)
	if e.casts != 2 || math.Abs(g.expressionDamage-449) > 1e-7 {
		t.Fatal(e, g.expressionDamage)
	}
	g.damage.Stats["CritChance"] = 50
	e.trigger(.5, &g)
	e.trigger(.6, &g)
	if e.casts != 2.75 {
		t.Fatal(e)
	}
}

func TestCascadeCountsUsesAndExplicitOverlap(t *testing.T) {
	f := fight{cascade: slamCascade{overlap: 1, specified: true}, seconds: 10}
	g := damageGroup{damage: native.SkillDamage{Stats: map[string]float64{}}}
	g.damage.Mods.Add("CascadeAftershocks", modifier.Base, 3, "tree.59540")
	for _, id := range []string{"GuillotineDrop", "ForgeHammer", "Fireball", "HammerOfTheGods", "GuillotineDrop"} {
		g.id = "Metadata/Items/Gem/SkillGem" + id
		f.cascadeStrike(&g, 1)
	}
	if f.cascade.uses != 3 || f.cascade.created != 3 || g.strikes != 1 || g.aftershocks != 1 {
		t.Fatal(f.cascade, g.strikes)
	}
}

func TestGloveMinimumAndUnknown(t *testing.T) {
	for _, tc := range []struct{ stat, code string }{{"LifeBonus", "invalid"}, {"ManaBonus", "invalid"}, {"Other", "unsupported"}} {
		r := calculation.Result{Stats: map[string]float64{}}
		gloveIssue(&r, "item", modifier.Modifier{Stat: tc.stat, Kind: modifier.Base, Value: 9})
		if len(r.Issues) != 1 || r.Issues[0].Code != tc.code {
			t.Fatal(r.Issues)
		}
	}
}

func TestWindBladeLimitDelayAndTargetArmour(t *testing.T) {
	target := native.Target{Resist: map[string]float64{"Physical": 25}}
	for _, tc := range []struct {
		count             int
		interval, seconds float64
		want              int
	}{
		{1, 0, 1.99, 0}, {1, 0, 2, 1}, {11, 0, 2, 10}, {2, 1, 2.9, 0}, {2, 1, 3, 2}, {2, 2, 2, 1}, {2, 2, 4, 2},
	} {
		damage, n := windBladeDamage(target, 100, tc.count, tc.interval, tc.seconds)
		if n != tc.want || damage != float64(n)*15 {
			t.Fatal(tc, damage, n)
		}
	}
}

func TestKaruiLifeCostDamageAndGuard(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"AttackDamagePct": 100, "LifeCost": 100, "ConversionPct": 60, "ManaFlaskAmount": 120}}
	r.Modifiers.Add("LifeCostPhysical", modifier.Base, 15, "tree.49874")
	r.Modifiers.Add("ManaFlaskGuardPct", modifier.Base, 100, "tree.49874")
	r.Modifiers.Add("DamageMin.cold", modifier.Base, 60, "gem.1.conversion")
	addLifeCostDamage(&r)
	eventStats(&r)
	cold := r.Modifiers.Resolve("DamageMin", modifier.Scope{"cold": true}).Base
	physical := r.Modifiers.Resolve("DamageMin", modifier.Scope{"physical": true}).Base
	if cold != 69 || physical != 6 || r.Stats["ManaFlaskGuard"] != 120 {
		t.Fatal(cold, physical, r.Stats)
	}
}

func TestCultureNeedsExplicitChoice(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"CultureChoice": 1}}
	chosenPassives(build.Model{Nodes: []int{34566}}, &r)
	if len(r.Issues) != 1 || r.Issues[0].Code != "missing" {
		t.Fatal(r.Issues)
	}
	for _, id := range []int{1718, 37, 49874} {
		r := calculation.Result{Stats: map[string]float64{"CultureChoice": 1}}
		chosenPassives(build.Model{Nodes: []int{34566, id}}, &r)
		if r.Stats["SelectedCulture"] != float64(id) || len(r.Issues) != 0 {
			t.Fatal(id, r.Issues)
		}
	}
}
