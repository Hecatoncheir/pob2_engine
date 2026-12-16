package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestNextParriedAttack(t *testing.T) {
	for _, tc := range []struct {
		kind, key string
		melee     bool
	}{{"projectileAttack", "AfterMeleeParry", true}, {"melee", "AfterProjectileParry", false}} {
		r := calculation.Result{Stats: map[string]float64{}}
		for _, k := range []string{"DamageMin.physical", "DamageMax.physical", "Seconds"} {
			r.Modifiers.Add(k, modifier.Base, 1, "test")
		}
		r.Modifiers.Add("Damage.attack", modifier.Increase, 100, "test")
		r.Modifiers.Add(tc.key, modifier.Increase, 40, "tree.27761")
		parryHit(&r, tc.kind, "physical", 2)
		state := parryState{melee: tc.melee, projectile: !tc.melee}
		if state.consume(nil) != 1 || math.Abs(state.consume(r.Stats)-1.2) > 1e-9 || state.consume(r.Stats) != 1 || state.uses != 1 {
			t.Fatal(r.Stats, state)
		}
	}
}

func TestBloodRemnantsTimingAndOverflow(t *testing.T) {
	const id = "Metadata/Items/Gem/SkillGemAscendancyLifeRemnants"
	for _, collect := range []string{"false", "true"} {
		r := calculation.Result{Stats: map[string]float64{"LifeUnreserved": 1000}}
		m := build.Model{Config: map[string]build.ConfigValue{"collectLifeRemnants": {Value: collect}}}
		r.Modifiers.Add("LifeRemnantsGranted", modifier.Base, 1, "tree.8415")
		prepareRemnants(m, &r, build.Gem{ID: id, Level: 20}, clientmeta.Actions(id)[0].Root, nil, "test")
		checkValues(t, r, map[string]float64{"LifeRemnantGain": 410, "LifeRemnantInterval": 3, "LifeRemnantKillChance": 25, "LifeRemnantDuration": 8})
		f := budget(m, r.Stats)
		f.remnants = remnantsFrom(r.Stats)
		for _, at := range []float64{0, 1, 2.999, 3} {
			f.advance(at)
			f.remnants.hit(f, 1)
			f.remnants.kill(f)
		}
		f.advance(5)
		f.report(r.Stats)
		expected := 0.
		if collect == "true" {
			expected = 500
		}
		checkValues(t, r, map[string]float64{"LifeRemnantsFromHits": 2, "LifeRemnantsFromKills": 1, "LifeRemnantsRestored": expected, "RotationLifeRemaining": 1000 + expected})
	}
}

func TestSupportColourTies(t *testing.T) {
	var m build.Model
	group := build.Group{}
	for range 3 {
		for _, id := range []string{"AhuanasAid", "AbidingHex", "Adhere"} {
			group.Gems = append(group.Gems, build.Gem{ID: "Metadata/Items/Gem/SupportGem" + id})
		}
	}
	m.Groups = []build.Group{group}
	r := calculation.Result{Stats: map[string]float64{}}
	r.Modifiers.Add("SupportMajority", modifier.Base, 1, "test")
	for _, stat := range []string{"ColdPerBlue", "LightningPerGreen", "FirePerRed"} {
		r.Modifiers.Add(stat, modifier.Base, 3, "test")
	}
	equipmentPassives(m, &r)
	for key, want := range map[string]float64{"ColdResistMax": 101, "FireResistMax": 101, "LightningResistMax": 101, "SkillCost": 70, "MovingSkillPenalty": 60, "IncomingCritBonus": 0} {
		if got := r.Modifiers.Resolve(key, nil).Apply(100, modifier.Exact); math.Abs(got-want) > 1e-9 {
			t.Errorf("%s = %g (%v)", key, got, r.Stats)
		}
	}
}

func TestBlindAppliedOnce(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"Evasion": 100}}
	r.Modifiers.Add("StolenSight", modifier.Base, 1, "tree")
	e := native.Encounter{Conditions: native.Conditions{"enemyBlinded": true, "dagger": true}}
	bladeProperties(&r)
	linkedPresence(build.Model{}, &r, &e)
	checkValues(t, r, map[string]float64{"Evasion": 100 + clientmeta.Hazards().Sight[1]})
}

func TestSlotRestriction(t *testing.T) {
	m := build.Model{Nodes: []int{9988}}
	if slotRestriction(m, "Body Armour", equipment{rarity: "MAGIC"}) == nil ||
		slotRestriction(m, "Body Armour", equipment{rarity: "NORMAL"}) != nil ||
		slotRestriction(m, "Ring 3", equipment{}) == nil {
		t.Fatal("ошибка ограничений слотов")
	}
	m.Nodes = append(m.Nodes, 34785)
	if slotRestriction(m, "Ring 3", equipment{}) != nil {
		t.Fatal("слот не открыт")
	}
}

func TestGrantDisambiguation(t *testing.T) {
	c := Calculator{clientData: clientData{Gems: []gem{{ID: "Metadata/Items/Gems/SkillGemLeylines", Name: "Leylines"}, {ID: "Metadata/Items/Gem/SkillGemAscendancyLeylines", Name: "Leylines"}}}}
	g, ok := c.grantedGem("Leylines")
	if !ok || g.ID != c.Gems[1].ID {
		t.Fatal(g.ID)
	}
}

func TestStormKillsSpawnRemnants(t *testing.T) {
	b := stormRun{f: fight{seconds: 10, remnants: lifeRemnants{gain: 100, probability: .25}}}
	b.f.hazards.kills = killEvents{interval: 1, next: 1}
	b.after(1, b.kill)
	for len(b.events) > 0 {
		event := b.events[0]
		b.events = b.events[1:]
		b.f.now = event.at
		event.run()
	}
	if v := b.f.remnants; v.fromKill != 2 || v.fromHit != 0 {
		t.Fatalf("Сгустки после 10 убийств: %+v", v)
	}
}

func TestPhasedDamageBetweenHits(t *testing.T) {
	s := map[string]float64{"LifeUnreserved": 1000, "PhasedDelay": 4, "PhasedDamage": 30, "EstimatedHitTaken": 70, "DefenceRollFactor": 1}
	p := defenceSeries{life: 1000, at: 1}
	p.take(s)
	p.recover(4, s)
	if p.life != 930 || s["PhasedDamagePaid"] != 0 {
		t.Fatal(p, s)
	}
	p.recover(6, s)
	p.recover(9, s)
	if p.life != 900 || s["PhasedDamagePaid"] != 30 {
		t.Fatal(p, s)
	}
}

func TestProximityDistance(t *testing.T) {
	for _, tc := range []struct{ distance, expected float64 }{{0, 0}, {3.5, 0}, {5.25, 10}, {7, 20}, {9, 20}} {
		for _, key := range []string{"ProjectileNear", "ProjectileFar"} {
			r := calculation.Result{Stats: map[string]float64{}}
			r.Modifiers.Add(key, modifier.Base, 1, "tree")
			m := build.Model{Config: map[string]build.ConfigValue{"enemyDistance": {Value: "given"}}}
			projectileProximity(m, &r, tc.distance)
			want := tc.expected
			if key == "ProjectileNear" {
				want = 20 - want
			}
			got := r.Modifiers.Resolve("Damage", native.HitScope("projectileAttack", "fire")).MoreFactor
			if math.Abs(100*(got-1)-want) > 1e-8 || r.Modifiers.Resolve("Damage", nil).Known {
				t.Fatal(tc, key, got)
			}
		}
	}
}

func TestStonefistAndBondedRune(t *testing.T) {
	var item equipment
	item.mods.Add("Armour", modifier.Base, 100, "base")
	item.mods.Add("Dex", modifier.Base, 14, "line.3")
	item.mods.Add("Int", modifier.Base, 5, "line.4")
	r := calculation.Result{Stats: map[string]float64{}}
	stonefist(81, &item, &r, "item")
	for key, want := range map[string]float64{"Armour": 0, "Dex": 0, "Int": 0, "Evasion": 120, "EnergyShield": 40, "AdditionalProjectileChance": 24, "CooldownRecovery": 5} {
		if item.mods.Resolve(key, nil).Apply(100, modifier.Exact) != 100+want {
			t.Fatal(key, item.mods)
		}
	}
	bondedRunes(&r, runeSockets{selected: []string{"RuneFire"}, category: 4}, "item")
	if r.Modifiers.Resolve("LifeBonus", nil).Base != 20 || r.Modifiers.Resolve("ManaBonus", nil).Base != 20 {
		t.Fatal(r)
	}
}

func TestAlternateQualityAndUmbralSouls(t *testing.T) {
	m := build.Model{MainGroup: 1}
	for _, name := range []string{"BallLightning", "SkeletalCleric", "SkeletalFrostMage"} {
		m.Groups = append(m.Groups, build.Group{Enabled: true, MinionCount: 2, Gems: []build.Gem{{ID: "Metadata/Items/Gems/SkillGem" + name, Quality: 20, Enabled: true}}})
	}
	r := calculation.Result{Stats: map[string]float64{}}
	r.Modifiers.Add("AdvancedQuality", modifier.Base, 1, "tree")
	r.Modifiers.Add("UmbralPerSkeleton", modifier.Base, 1, "tree")
	r.Modifiers.Add("EnergyShield", modifier.Base, 100, "test")
	advancedQuality(m, &r)
	umbralSouls(m, &r)
	checkValues(t, r, map[string]float64{"ExpectedNovaProjectiles": .8, "ProjectileNovaChance": 10, "EnergyShield": 130, "UmbralSouls": 4})
	if r.Modifiers.Resolve("GainCold", nil).Base != 20 {
		t.Fatal(r.Modifiers)
	}
}

func TestSpectralImpaleWindow(t *testing.T) {
	var v impaleEvents
	d := native.SkillDamage{Stats: map[string]float64{}, Target: native.Target{Threshold: 12}}
	d.Mods.Add("Neurotoxin", modifier.Base, 1, "tree")
	v.extractSpectral(1, &d, 100, 60)
	if v.triggers != 1 || v.activeUntil != 6 || v.immuneUntil != 18 || d.Stats["ChaosAverage"] != 160 {
		t.Fatal(v, d.Stats)
	}
	v.extractSpectral(8, &d, 100, 60)
	if v.triggers != 1 {
		t.Fatal(v)
	}
	v.extractSpectral(18, &d, 100, 60)
	if v.triggers != 2 {
		t.Fatal(v)
	}
}

func TestSurgeAndApparition(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	for _, el := range []string{"Cold", "Fire", "Lightning"} {
		r.Modifiers.Add(el+"SurgePerCharge", modifier.Base, 1, "tree")
	}
	v := surgeState{}
	v.setup(build.Model{}, &r)
	v.gain(1, 7)
	g := damageGroup{id: "Metadata/Items/Gems/SkillGemLightningArrow", damage: native.SkillDamage{Stats: map[string]float64{"WeaponPhysicalMax": 100, "WeaponPhysicalMin": 100, "HitChance": 100}}}
	if v.count != 6 || !v.use(&g, 2) || v.count != 5 {
		t.Fatal(v)
	}
	v.level, v.hits = 20, 1
	v.blast(&g)
	if math.Abs(g.surgeDamage-651) > 1e-6 {
		t.Fatal(g.surgeDamage)
	}
	v.expire(16)
	if v.expired != 5 || v.count != 0 {
		t.Fatal(v)
	}
	f := fight{}
	f.charges.pools[power].current = 1
	g.damage.Mods.Add("ApparitionOnCast", modifier.Base, 1, "tree")
	if f.apparition(&g) {
		t.Fatal("Атака потратила заряд")
	}
	g.id = "Metadata/Items/Gems/SkillGemArc"
	if !f.apparition(&g) || f.apparition(&g) || f.apparitions != 1 {
		t.Fatal(f.apparitions)
	}
}

func TestBeastIntervals(t *testing.T) {
	for _, tc := range []struct {
		active, seconds string
		want            float64
	}{{"false", "21", 0}, {"true", "20", 1}, {"true", "21", 2}, {"true", "60", 3}} {
		r := calculation.Result{Stats: map[string]float64{}}
		r.Modifiers.Add("BeastSpiritInterval", modifier.Base, 20, "tree")
		m := build.Model{Config: map[string]build.ConfigValue{"uniqueTamedBeast": {Value: tc.active}, "rotationSeconds": {Value: tc.seconds}}}
		beastPossession(m, &r)
		if r.Stats["BeastSpiritWindows"] != tc.want || (len(messages(r.Issues)) > 0) != (tc.active == "true") {
			t.Fatal(tc, r)
		}
	}
}
