package engine

import (
	"math"
	"strconv"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func combatTestModel(values map[string]float64) build.Model {
	m := build.Model{Config: map[string]build.ConfigValue{}}
	for k, v := range values {
		m.Config[k] = build.ConfigValue{Type: "number", Value: strconv.FormatFloat(v, 'g', -1, 64)}
	}
	return m
}

func TestClientCounterCaps(t *testing.T) {
	for _, rule := range combatCounters {
		t.Run(rule.source, func(t *testing.T) {
			r := calculation.Result{Stats: map[string]float64{}}
			r.Modifiers.Add(rule.source, modifier.Base, 8, "test")
			applyCounters(build.Model{}, &r, native.Encounter{})
			if len(r.Issues) != 1 || r.Issues[0].Code != "missing" {
				t.Fatal(r.Issues)
			}
			for _, v := range []float64{0, 2, 100} {
				test := calculation.Result{Modifiers: r.Modifiers[:1:1]}
				applyCounters(combatTestModel(map[string]float64{rule.input: v}), &test, native.Encounter{})
				want := 8 * v
				if rule.cap > 0 {
					want = min(want, rule.cap)
				}
				for _, m := range test.Modifiers[1:] {
					if m.Value != want || m.Kind != rule.kind {
						t.Fatal(v, m, want)
					}
				}
				if len(test.Modifiers) < 2 || len(test.Issues) != 0 {
					t.Fatal(test.Modifiers, test.Issues)
				}
			}
		})
	}
}

func TestClientCounterFromRealTree(t *testing.T) {
	flags := native.Conditions{"sword": true}
	tree, err := native.AllocatedWithConditions("Warrior", 0, []int{59263, 55982, 25362}, nil, nil, flags)
	if err != nil {
		t.Fatal(err)
	}
	r := calculation.Result{Modifiers: tree.Modifiers}
	applyCounters(combatTestModel(map[string]float64{"recentKills": 11, "spentCombo": 10, "necroticPoisons": 4}), &r, native.Encounter{})
	for key, want := range map[string]float64{"Damage": 20 + 40, "ImpaleMagnitude": 45, "Speed": 20} {
		if got := r.Modifiers.Resolve(key, modifier.Scope{"attack": true}).Increased; got != want {
			t.Errorf("%s %g", key, got)
		}
	}
}

func TestClientLuckAndConversion(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"AttackDamagePct": 100}}
	r.Modifiers.Add("Seconds", modifier.Base, 1, "test")
	addRange(&r, "lightning", weaponStats{Min: 10, Max: 70}, 1, "test")
	r.Modifiers.Add("LuckyLightningChance", modifier.Base, 30, "test")
	r.Modifiers.Add("LuckyHitChance", modifier.Base, 20, "test")
	hit, err := combinedHit(&r, "melee", "lightning")
	if err != nil || hit.Average != 45 {
		t.Fatal(hit, err)
	}
	r.Modifiers.Add("AvatarOfFire", modifier.Base, 1, "test")
	r.Stats = map[string]float64{}
	hit, err = combinedHit(&r, "melee", "lightning")
	if err != nil || hit.Average != 31.5 || r.Stats["FireAverage"] != 31.5 || r.Stats["LightningAverage"] != 0 {
		t.Fatal(hit, r.Stats, err)
	}
	if r.Modifiers.Resolve("DamageMin", modifier.Scope{"lightning": true}).Base != 10 {
		t.Fatal("Изменены исходные диапазоны")
	}
}

func TestClientUnarmedAndSkillLevels(t *testing.T) {
	m := build.Model{Class: "Monk", Nodes: []int{19955, 64601}, Groups: []build.Group{{Enabled: true, Gems: []build.Gem{{ID: frostboltID, Enabled: true, Level: 10}}}}}
	r := calculation.Result{Stats: map[string]float64{}}
	r.Modifiers.Add("OuterBaseEvasion", modifier.Base, 149, "test")
	r.Modifiers.Add("HelmetItemES", modifier.Base, 39, "test")
	w, ok := hollowPalm(m, &r, 1)
	if !ok || w.Min != 11 || w.Max != 17 || w.Crit != 5.3 || r.Modifiers.Resolve("Speed", modifier.Scope{"attack": true}).MoreFactor != 1.01 {
		t.Fatal(ok, w, r.Modifiers)
	}
	actual := withSkillQuality(m, &r)
	if actual.Groups[0].Gems[0].Level != 11 || m.Groups[0].Gems[0].Level != 10 {
		t.Fatal(actual.Groups, m.Groups)
	}
}

func TestClientResourceKeystones(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"EnergyShield": 80, "BaseManaCost": 12, "ManaCost": 12}}
	r.Modifiers.Add("EldritchBattery", modifier.Base, 1, "test")
	m := build.Model{Class: "Monk", Level: 10}
	plain := calculation.Result{Stats: map[string]float64{}}
	addResources(m, &plain)
	clientCombat(m, &r, nil)
	addResources(m, &r)
	finalSkillCosts(&r)
	if r.Stats["EnergyShield"] != 0 || r.Stats["Mana"] != plain.Stats["Mana"]+80 || r.Stats["ManaCost"] != 24 {
		t.Fatal(r.Stats)
	}
}

func TestClientRollDefence(t *testing.T) {
	s := map[string]float64{"MaximumNightguard": 100}
	var p defenceSeries
	if p.reserveNightguard(60, s) != 0 {
		t.Fatal(s)
	}
	p.at = 1
	if p.reserveNightguard(50, s) != 50 || p.reserveNightguard(40, s) != 0 {
		t.Fatal(s)
	}
	p.at = 5
	if p.reserveNightguard(61, s) != 61 || p.reserveNightguard(60, s) != 0 || s["NightguardPrevented"] != 160 {
		t.Fatal(s)
	}
	a := armourEvents{base: 200, left: 200, overbreak: true}
	if !a.apply(1, 500, 4) || a.left != -200 {
		t.Fatal(a)
	}
	a.advance(5)
	if a.left != 200 || a.broken {
		t.Fatal(a)
	}
}

func TestClientEventIsolation(t *testing.T) {
	m := combatTestModel(map[string]float64{"baseKills": 4, "killLife": 1000, "enemyMaxLife": 10000, "minionLifeBase": 500, "minionHitSize": 250, "baseCurseDelay": 3, "baseHits": 8})
	r := calculation.Result{Stats: map[string]float64{"FullDPS": 100}}
	for key, v := range map[string]float64{"BurningExplosion": 5, "MinionColdResistMax": 5, "MinionColdResist": 85, "MinionLifeAsShield": 15, "ExtraCurse": 1, "Cull": 1, "ManaCleanseIgnite": 1, "BowExtraProjectileChance": 215} {
		r.Modifiers.Add(key, modifier.Base, v, "test")
	}
	r.Modifiers.Add("CurseDelay", modifier.Increase, -20, "test")
	r.Modifiers.Add("HexMaster", modifier.Base, 1, "test")
	clientScenarios(m, &r, native.Conditions{"manaFlaskUsed": true, "enemyBurning": true, "bow": true, "projectileSkill": true, "attackSkill": true}, nil)
	for k, want := range map[string]float64{"ExpectedProjectiles": 3.15, "IncomingIgniteDuration": 0, "FullDPS": 100, "MinionShield": 75, "MinionColdHitTaken": 50, "NearbyFireExplosionDamage": 20, "CurseActivationSeconds": 4.8, "CullLifeThreshold": 3500} {
		if v, ok := r.Stats[k]; !ok || math.Abs(v-want) > 1e-8 {
			t.Errorf("%s — %g, ожидалось %g", k, v, want)
		}
	}
}

func TestClientReloadAndChargeEvents(t *testing.T) {
	s := map[string]float64{"BoltCount": 4, "WeaponSpeed": 2, "BoltReloadBase": 2}
	r := calculation.Result{Stats: s}
	r.Modifiers.Add("InstantReloadChance", modifier.Base, 30, "test")
	r.Modifiers.Add("SaveAmmo", modifier.Base, 20, "test")
	rate := boltRate(&r, 2)
	if s["BoltReloadSeconds"] != 1.4 || s["ShotsPerLoad"] != 5 || math.Abs(rate-5/3.9) > 1e-8 {
		t.Fatal(rate, s)
	}
	var g damageGroup
	g.damage.Stats = map[string]float64{}
	g.damage.Mods.Add("RotateCharges", modifier.Base, 1, "test")
	g.damage.Mods.Add("RetainChargeChance", modifier.Base, 100, "test")
	g.damage.Mods.Add("ManaOnPowerSpent", modifier.Base, 3, "test")
	c := chargeSet{mana: &poolBudget{cap: 90}, maxMana: 100}
	c.pools[power].limit = 3
	c.grant(1, &g, frenzy, 1)
	if c.consume(&g, power, 1) != 1 || c.pools[power].current != 1 || c.mana.current != 3 {
		t.Fatal(c.pools, c.mana)
	}
}

func TestClientWarbandChoice(t *testing.T) {
	m := build.Model{Class: "Duelist", AscendancyID: 1, Nodes: []int{635, 2349, 52449}}
	if nodes := eligibleNodes(m); !nodes[635] || nodes[2349] || nodes[52449] {
		t.Fatal(nodes)
	}
	for _, id := range []int{2349, 52449} {
		m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{{ID: native.WarbandGem(id), Enabled: true}}}}
		nodes := eligibleNodes(m)
		if !nodes[635] || !nodes[id] || len(nodes) != 2 {
			t.Fatal(id, nodes)
		}
	}
}

func TestClientWitherInRotation(t *testing.T) {
	var groups []*damageGroup
	for i := 1; i <= 2; i++ {
		d := native.SkillDamage{Stats: map[string]float64{"ChaosAverage": 100, "HitDPS": 100}}
		d.Mods.Add("WitherOnHit", modifier.Base, 50, "test")
		d.Mods.Add("EntryWitherStack", modifier.Base, 1, "test")
		d.Mods.Add("TargetTaken", modifier.Base, 10, "test")
		groups = append(groups, &damageGroup{index: i, damage: d, rate: 1})
	}
	_, _, common := contributions(groups, map[string]float64{})
	// Два источника по два заряда за четыре секунды, один заряд при входе.
	if common.WitheredTaken(0) != 25 || common.WitheredTaken(9) != 50 || common.Taken != 10 {
		t.Fatal(common)
	}
}

func TestClientObservedSeries(t *testing.T) {
	m := build.Model{MainGroup: 1}
	r := calculation.Result{Stats: map[string]float64{"RotationManaSpent": 250, "Mana": 100}}
	for key, v := range map[string]float64{"SurgeOnCrit": 50, "ManaArchon": 1, "ComboOnAttack": 1, "MinionWither": 10} {
		r.Modifiers.Add(key, modifier.Base, v, "test")
	}
	attack := &damageGroup{index: 1, strikes: 4, damage: native.SkillDamage{Stats: map[string]float64{"HitChance": 50, "CritChance": 50, "AttackDamagePct": 100}}}
	spell := &damageGroup{index: 2, strikes: 1, damage: native.SkillDamage{Stats: map[string]float64{"CritChance": 100}}}
	summon := &damageGroup{index: 3, minion: true, rate: 1, damage: native.SkillDamage{Stats: map[string]float64{"MinionCount": 2, "MinionAttackRate": 2}}}
	groups := []*damageGroup{attack, spell, summon}
	clientScenarios(m, &r, native.Conditions{}, groups)
	for k, want := range map[string]float64{"ManaArchonTriggers": 1, "ManaArchonThresholds": 2, "ComboAfterSeries": 2, "ArcaneSurgeProbability": 1 - .5*math.Pow(.875, 4), "MinionWitheredStacks": 1.6} {
		if v, ok := r.Stats[k]; !ok || math.Abs(v-want) > 1e-8 {
			t.Errorf("%s — %g, ожидалось %g", k, v, want)
		}
	}
	m.Config = combatTestModel(map[string]float64{"baseSpentMana": 0, "baseHits": 0, "baseCritHits": 0, "minionHitsRate": 0}).Config
	clientScenarios(m, &r, native.Conditions{}, groups)
	for _, key := range []string{"ManaArchonTriggers", "ComboAfterSeries", "ArcaneSurgeProbability", "MinionWitheredStacks"} {
		if r.Stats[key] != 0 {
			t.Fatal(key, r.Stats)
		}
	}
}

func TestClientGrenadeWeaponAndCharges(t *testing.T) {
	w, m := grenadeBuild(t)
	w.Items = append(w.Items, flaskBases()...)
	m.Items[0].Raw = "Wooden Club"
	if _, ok := modelResult(t, w, m).Stats["WeaponPhysicalMin"]; ok {
		t.Fatal("Нет разрешающего узла")
	}
	path, err := native.Path(m.Class, 0, nil, 33420)
	if err != nil {
		t.Fatal(err)
	}
	m.Nodes = path
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "10"}
	noFlask := modelResult(t, w, m)
	if noFlask.Stats["ManaFlaskChargeMisses"] == 0 || noFlask.Stats["Group1Uses"] != 0 {
		t.Fatal(noFlask.Stats["ManaFlaskChargeMisses"], noFlask.Stats["Group1Uses"], noFlask.Issues)
	}
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Item Class: Mana Flasks\nRarity: NORMAL\nUltimate Mana Flask\n--------\nRecovers 310 Mana over 3 Seconds\nConsumes 10 of 25 Charges on use"})
	m.Slots["Flask 2"] = 3
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"WeaponPhysicalMax": 10, "Group1Uses": 2, "ManaFlaskChargesSpent": 20, "ManaFlaskChargesRemaining": 5})
	if r.Stats["FullDPS"] <= 0 || r.Stats["ManaFlaskChargeMisses"] == 0 {
		t.Fatal(r.Stats["FullDPS"], r.Issues)
	}
	m.Groups[0] = boltGroup(explosiveID)
	if modelResult(t, w, m).Stats["WeaponPhysicalMax"] != 0 {
		t.Fatal("Исключение перенесено на другое умение")
	}
}

func TestDelayedDangerDamage(t *testing.T) {
	for seconds, want := range map[float64]float64{0: 0, .9: 0, 1: 25, 2.9: 50, 4: 100, 7: 100} {
		r := calculation.Result{}
		r.Modifiers.Add("HazardDamagePerSecond", modifier.Base, 25, "tree.45329")
		applyCounters(combatTestModel(map[string]float64{"armedSeconds": seconds}), &r, native.Encounter{})
		if got := r.Modifiers.Resolve("Damage", nil).Increased; got != want {
			t.Fatal(seconds, got, want)
		}
	}
}
