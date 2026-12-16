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

func perforateModel(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	const sword = "Vampiric Longsword"
	w.Items = []baseItem{{Name: sword, Slots: []string{"Weapon 1"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/TwoHandWeapons/TwoHandSwords/FourTwoHandSword3", Weapon: [4]int{15, 25, 800, 500}}}}
	m.Items = []build.Item{{ID: 1, Raw: sword}}
	m.Slots = map[string]int{"Weapon 1": 1}
	m.Groups[0].Gems = []build.Gem{rotationGem("SkillGemPerforate", 5), rotationGem("SupportGemCrescendo", 1)}
	w.Gems = nil
	for _, g := range m.Groups[0].Gems {
		w.Gems = append(w.Gems, gem{ID: g.ID})
	}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "10"}, "hitChance": {Value: "100"}}
	return w, m
}

func TestPerforateRepeatAndContact(t *testing.T) {
	w, m := perforateModel(t)
	a := modelResult(t, w, m)
	s := a.Stats
	if s["Group1FinalRepeats"] == 0 || s["FullAilmentDPS"] <= 0 || s["Group1DrillInterval"] != .15 {
		t.Fatal(a.Issues)
	}
	if s["Group1Stabs"]+s["Group1FinalStrikes"]-s["Group1FinalRepeats"] != s["Group1Uses"] || s["Group1FinalStrikes"] != s["Group1DrillContacts"] {
		t.Fatal(s["Group1Uses"], s["Group1FinalRepeats"])
	}
	m.Config["drillContactSeconds"] = build.ConfigValue{Value: "0.45"}
	b := modelResult(t, w, m).Stats
	if b["Group1DrillContacts"] <= s["Group1DrillContacts"] || b["Group1DrillContacts"] > 3*s["Group1DrillContacts"] || b["FullDPS"] <= s["FullDPS"] || s["RotationManaSpent"] != b["RotationManaSpent"] || b["FullAilmentDPS"] >= 3*s["FullAilmentDPS"] {
		t.Fatal(b["Group1DrillContacts"], b["FullDPS"])
	}
	m.Groups[0].Gems[1].Enabled = false
	c := modelResult(t, w, m).Stats
	if c["Group1FinalRepeats"] != 0 || c["Group1FinalStrikes"] <= 0 {
		t.Fatal(c["Group1FinalRepeats"])
	}
}

func TestPerforateStanceAndHerald(t *testing.T) {
	w, m := perforateModel(t)
	m.Config["perforateReadied"] = build.ConfigValue{Value: "true"}
	m.Config["onBloodStance"] = build.ConfigValue{Value: "true"}
	base := modelResult(t, w, m).Stats
	herald := build.Gem{ID: "Metadata/Items/Gem/SkillGemHeraldOfBlood", Level: 5, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: herald.ID})
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{herald}})
	r := modelResult(t, w, m)
	s := r.Stats
	if base["Group1CoatingHits"] != 2 || s["HeraldBloodMagnitude"] <= 0 || s["FullAilmentDPS"] <= base["FullAilmentDPS"] || s["FullHitDPS"] != base["FullHitDPS"] {
		t.Fatal(base["Group1CoatingHits"], s["HeraldBloodMagnitude"], s["FullAilmentDPS"], r.Issues)
	}
}

func TestCombatControlAndRecovery(t *testing.T) {
	m := build.Model{Config: map[string]build.ConfigValue{"incomingDuration": {Value: "4"}, "incomingDot": {Value: "10"}}}
	r := calculation.Result{Stats: map[string]float64{}}
	flags := native.Conditions{"incomingFreeze": true, "incomingLightStun": true, "newDot": true}
	r.Modifiers.Add("IncomingFreezeDuration", modifier.Increase, -75, "test")
	r.Modifiers.Add("StunAvoidance", modifier.Base, 50, "test")
	r.Modifiers.Add("DotTransition", modifier.Base, 1, "test")
	openingDisables(m, &r, flags)
	clientScenarios(m, &r, flags, nil)
	if r.Stats["RotationDisabledSeconds"] != 2 || r.Stats["IncomingDotTotal"] != 140 {
		t.Fatal(r.Stats)
	}
	p := defenceSeries{life: 200}
	p.applyDot(2.5, r.Stats)
	if p.life != 172.5 {
		t.Fatal(p.life)
	}
	s := map[string]float64{"LifeUnreserved": 500, "EstimatedHitTaken": 150, "DeflectedLifeRecoup": 20, "ShieldRecoupPerHit": 40, "Armour": 12, "EnergyShield": 50}
	p.recoupHit(s, 150)
	p.restoreRecoup(s, 4)
	if p.shield != 12 || p.life != 182.5 {
		t.Fatal(p.shield, p.life)
	}
}

func TestCombatWindows(t *testing.T) {
	var w procWindow
	w.add(4, .3)
	w.add(6, .5)
	if math.Abs(w.probability(3)-.65) > 1e-9 || w.probability(4) != .5 || w.probability(6) != 0 {
		t.Fatal(w)
	}
}

func TestMinionSurvivesExtraHit(t *testing.T) {
	c := clientScenario{seconds: 10, m: build.Model{Config: map[string]build.ConfigValue{"incomingInterval": {Value: "1"}, "minionLifeBase": {Value: "500"}, "minionHitSize": {Value: "200"}}}, s: map[string]float64{}}
	c.summonSeries()
	if c.s["MinionPhysicalActiveSeconds"] != 3 {
		t.Fatal(c.s)
	}
	c.mods.Add("MinionPhysicalReduction", modifier.Base, 25, "test")
	c.summonSeries()
	if c.s["MinionPhysicalActiveSeconds"] != 4 {
		t.Fatal(c.s)
	}
}

func TestTimedBuffsExpireBetweenActions(t *testing.T) {
	var window procWindow
	window.add(2, .5)
	window.add(4, .25)
	// 2 × (1 − 0,5 × 0,75) + 2 × 0,25
	if got := window.expectedSeconds(0, 7); math.Abs(got-1.75) > 1e-10 {
		t.Fatal(got)
	}
	p := passiveFight{stats: map[string]float64{}}
	p.effects = combatWindows{commandChance: .5, archonDuration: 10, recovery: 20}
	if p.commandArchon(0) != .5 || p.commandArchon(1) != .75 {
		t.Fatal(p.effects)
	}
	if got := p.effects.commandSeconds(1, 11); got != 7 {
		t.Fatal(got)
	}
	if got := p.commandArchon(12); got != .125 {
		t.Fatal(got)
	}
}

func TestArchonManaThresholdAndLockout(t *testing.T) {
	p := passiveFight{stats: map[string]float64{"Mana": 100}}
	var mods modifier.List
	mods.Add("ManaArchon", modifier.Base, 1, "test")
	p.windows(build.Model{}, mods)
	g := damageGroup{id: rotationGem("SkillGemFrostbolt", 10).ID, damage: native.SkillDamage{Stats: map[string]float64{"ColdAverage": 90, "ChaosAverage": 10}}}
	p.action(&g, 0, 90)
	if v := p.archonHit(&g, 0, 1); v != 1 {
		t.Fatal(v)
	}
	p.action(&g, 2, 10)
	if v := p.archonHit(&g, 3, 1); v != 1.125 {
		t.Fatal(v)
	}
	p.action(&g, 15, 100)
	if v := p.archonHit(&g, 15, 1); v != 1 {
		t.Fatal(v)
	}
	p.action(&g, 32, 100)
	if p.stats["ElementalArchonActivations"] != 2 {
		t.Fatal(p.stats)
	}
}

func TestAuxiliaryEventsDoNotRetagMainSkill(t *testing.T) {
	m := build.Model{MainGroup: 1, Groups: []build.Group{
		{Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFrostbolt", 10)}},
		{Enabled: true, Gems: []build.Gem{{ID: "Metadata/Items/Gem/SkillGemIceFragments", Level: 10, Enabled: true}}},
	}}
	flags := native.Conditions{}
	clientConditions(m, &calculation.Result{}, native.Encounter{Conditions: flags})
	if !flags["hasFragmentSource"] || flags["fragmentSkill"] {
		t.Fatal(flags)
	}
	m.Groups[1].Enabled = false
	flags = native.Conditions{}
	clientConditions(m, &calculation.Result{}, native.Encounter{Conditions: flags})
	if flags["hasFragmentSource"] {
		t.Fatal(flags)
	}
}

func TestPerforateStunRequiresThresholdAndExcludesBleed(t *testing.T) {
	w, m := perforateModel(t)
	m.Config["thresholdMode"] = build.ConfigValue{Value: "manual"}
	a := modelResult(t, w, m).Stats
	if _, ok := a["EstimatedFirstHeavyStunSeconds"]; ok {
		t.Fatal(a["EstimatedFirstHeavyStunSeconds"])
	}
	m.Config["enemyHeavyStunThreshold"] = build.ConfigValue{Value: "100"}
	b := modelResult(t, w, m).Stats
	rate := a["FullHitDPS"] * 1.5 * 1.5
	if rate == 0 || math.Abs(b["RotationHeavyStunPerSecond"]-rate) > 1e-8 || math.Abs(b["EstimatedFirstHeavyStunSeconds"]-100/rate) > 1e-8 || a["FullDPS"] != b["FullDPS"] {
		t.Fatal(rate, b["RotationHeavyStunPerSecond"], b["EstimatedFirstHeavyStunSeconds"])
	}
}

func TestBloodExplosionAreaIsLocal(t *testing.T) {
	w, m := perforateModel(t)
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	herald := build.Gem{ID: "Metadata/Items/Gem/SkillGemHeraldOfBlood", Level: 10, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: herald.ID})
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{herald}})
	group := &m.Groups[len(m.Groups)-1]
	plain := modelResult(t, w, m).Stats
	for _, tc := range []struct {
		id  string
		pct float64
	}{{"SupportGemMagnifiedEffect", 35}, {"SupportGemMagnifiedEffectTwo", 45}} {
		group.Gems = []build.Gem{herald, rotationGem(tc.id, 1)}
		r := modelResult(t, w, m)
		for _, issue := range r.Issues {
			if issue.Code == "unsupported" {
				t.Fatal(issue)
			}
		}
		checkValues(t, r, map[string]float64{"HeraldBloodExplosionAreaPct": tc.pct, "HeraldBloodExplosionRadius": 15 * math.Sqrt(1+tc.pct/100), "FullDPS": plain["FullDPS"]})
		if r.Stats["SkillRadius"] != plain["SkillRadius"] {
			t.Fatal("Поддержка Вестника изменила область основной атаки")
		}
		group.Gems[1].Enabled = false
		checkValues(t, modelResult(t, w, m), map[string]float64{"HeraldBloodExplosionRadius": 15})
	}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "0"}
	if modelResult(t, w, m).Stats["HeraldBloodExplosionRadius"] != 0 {
		t.Fatal("Вестник действует без духа")
	}
}
