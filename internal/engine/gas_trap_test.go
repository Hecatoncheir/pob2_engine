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

func TestCloudHasNoHit(t *testing.T) {
	w, m := trapModel(t, "PoisonTrap")
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "6"}
	m.Groups[0].Gems[0].Quality = 20
	r := modelResult(t, w, m)
	s := r.Stats
	if s["Group1CloudSeconds"] <= 0 || s["Group1CloudSeconds"] > 6 || s["FullDPS"] <= 0 {
		t.Fatal(s["Group1CloudSeconds"], s["FullDPS"])
	}
	rate := 160 * 1.2 * clientmeta.Ailments().PoisonPct / 100
	checkValues(t, r, map[string]float64{"FullHitDPS": 0, "Group1GasExplosions": 0, "GasPoisonDPS": rate, "FullDPS": rate * s["Group1CloudSeconds"] / 6})
}

func TestGasDetonator(t *testing.T) {
	w, m := trapModel(t, "PoisonTrap", "FireTrap")
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "6"}
	m.Config["igniteChance"] = build.ConfigValue{Value: "0"}
	m.Groups[0].Gems = append(m.Groups[0].Gems, rotationGem("SupportGemFireMastery", 1), rotationGem("SupportGemFireInfusion", 1))
	m.Items[0].Raw += "\nSkills which Throw Traps have +1 Cooldown Uses"
	r := modelResult(t, w, m)
	count := r.Stats["Group1GasExplosions"]
	if count <= 0 || count > r.Stats["Group1Uses"] {
		t.Fatal(count, r.Stats["Group1Uses"])
	}
	checkValues(t, r, map[string]float64{"LinkedLevel": 2, "StoredUses": 4, "GasExplosionAverage": 193 * 1.25, "Group1LinkedHitDPS": 193 * 1.25 * count / 6})
}

func TestGasLifetime(t *testing.T) {
	group := &damageGroup{link: &linkedAction{}}
	c := &group.link.cloud
	c.last, c.until = 2, 10
	p := poisonSeries{now: 2, clouds: []gasCloud{{owner: group, start: 2, end: 10, weight: 1, dps: 3}}}
	p.advance(4)
	p.clouds = append(p.clouds, gasCloud{owner: group, start: 4, end: 12, weight: 1, dps: 3})
	p.advance(15)
	p.advance(20)
	c.advance(4)
	c.until = 12
	c.advance(15)
	c.advance(20)
	if c.seconds != 10 || c.damage != 30 {
		t.Fatal(c)
	}
}

func TestExposureAfterIgnite(t *testing.T) {
	f := fight{}
	d := native.SkillDamage{Stats: map[string]float64{"FireAverage": 100}, Target: native.Target{Chance: map[string]float64{"Ignite": 100}, Resist: map[string]float64{"Fire": 50}, ExposurePct: 10}}
	d.Mods.Add("ExposureOnIgniteMS", modifier.Base, 8000, "test")
	f.igniteExposure(d, 0)
	if f.fireExposure(d).Target.Resist["Fire"] != 30 || d.Target.Resist["Fire"] != 50 {
		t.Fatal("Повторная восприимчивость или изменение самой цели")
	}
	f.now = 8
	if f.fireExposure(d).Target.Resist["Fire"] != 50 {
		t.Fatal("Восприимчивость не закончилась")
	}
}

func TestShadesAndCooldownScope(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	r.Modifiers.Add("CooldownRecovery.trap", modifier.Increase, 52, "tree.1")
	r.Modifiers.Add("CooldownRecovery", modifier.Increase, 40, "gem.1.1")
	r.Modifiers.Add("CooldownRecovery", modifier.Increase, 8, "tree.2")
	var local modifier.List
	local.Add("ShadeLife", modifier.More, 50, "gem.2.2")
	local.Add("CooldownRecovery", modifier.Increase, 40, "gem.2.3")
	c, ok := utilityAction(decoyID)
	if !ok {
		t.Fatal("Нет действия Козла отпущения")
	}
	utilityShade(&r, build.Gem{Level: 20}, c, local, "gem.2.1")
	if r.Stats["ScapegoatShadeLife"] != 2620 || math.Abs(r.Stats["ScapegoatCooldown"]-3/1.48) > 1e-8 {
		t.Fatal(r.Stats)
	}
}

func TestCombinedLocalDefence(t *testing.T) {
	var item equipment
	if !item.localProperty("+125 to evasion rating and +40 to maximum energy shield", "item") || item.local.Resolve("Evasion", nil).Base != 125 || item.local.Resolve("EnergyShield", nil).Base != 40 {
		t.Fatal(item.local)
	}
	if item.localProperty("+5 to evasion rating and +4 to maximum energy shield when stunned", "item") || len(item.local) != 2 {
		t.Fatal(item.local)
	}
}
