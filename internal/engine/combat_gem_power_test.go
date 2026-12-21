package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"testing"
)

func TestVolatilityDelayAndDefences(t *testing.T) {
	f := fight{life: poolBudget{cap: 999, current: 999}, mana: poolBudget{cap: 200, current: 200}}
	f.gems.stats = map[string]float64{"Life": 1000, "ManaBeforeLifePct": 50}
	*f.shieldPool() = 100
	f.addVolatility(1)
	f.now = .09
	f.addVolatility(5)
	f.now = 2
	f.addVolatility(2)
	f.now = 4
	f.detonateVolatility()
	if f.gems.powerEffects.amount != 3 || f.life.current != 999 {
		t.Fatal("Нарушена задержка взрыва")
	}
	f.now = 6
	f.detonateVolatility()
	if f.gems.powerEffects.until != 16 || f.gems.powerEffects.chaos != 3 || f.life.current != 899 || f.mana.current != 100 || *f.shieldPool() != 0 {
		t.Fatal(f.gems.powerEffects, f.life.current, f.mana.current)
	}
	f.addVolatility(250)
	if f.gems.powerEffects.amount != 200 {
		t.Fatal("Превышен предел нестабильности")
	}
	f.now = 10
	f.detonateVolatility()
	if !f.dead {
		t.Fatal("Смертельный взрыв не остановил бой")
	}
}

func TestSelfBloodFromVampiricHits(t *testing.T) {
	f := fight{}
	f.gems.stats = map[string]float64{"Life": 1000}
	var g damageGroup
	g.support.power.bloodPct = 10
	f.powerHit(&g, 0)
	f.powerHit(&g, 8)
	if f.gems.powerEffects.selfBlood != 500 || f.consumeSelfBlood(1000, 1000) != 1000 || f.consumeSelfBlood(1000, 800) != 600 || f.consumeSelfBlood(600, 500) != 400 {
		t.Fatal(f.gems.powerEffects)
	}
	if f.gems.powerEffects.selfBlood != 200 {
		t.Fatal("Неверный остаток Осквернённой крови")
	}
	f.gems.powerEffects.immune = true
	f.powerHit(&g, 1)
	if f.gems.powerEffects.selfBlood != 200 {
		t.Fatal("Не учтён иммунитет")
	}
}

func powerModel(t *testing.T, active, support string, options map[string]string) calculation.Result {
	t.Helper()
	w, m := rotationModel(t)
	a := rotationGem("SkillGem"+active, 10)
	if active == "SkeletalSniper" || active == "SeismicCry" {
		w.Gems = append(w.Gems, gem{ID: a.ID})
	}
	w.Gems = append(w.Gems, gem{ID: support, Support: true})
	m.Groups[0].Gems = []build.Gem{a, {ID: support, Enabled: true, Level: 1}}
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "rotationSeconds": {Value: "10"}, "minionCount": {Value: "2"}}
	for k, v := range options {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	r := modelResult(t, w, m)
	requireNoGemLimit(t, r)
	return r
}

func TestCommandPower(t *testing.T) {
	run := func(key, enabled string) calculation.Result {
		return powerModel(t, "SkeletalSniper", "Metadata/Items/Gem/SupportGem"+key, map[string]string{"minionSpecial": enabled})
	}
	no := run("Commandment", "false")
	yes := run("Commandment", "true")
	checkValues(t, no, map[string]float64{"FullDPS": 0})
	checkValues(t, yes, map[string]float64{"MinionCommands": 3, "MinionDPS": 0})
	if yes.Stats["FullDPS"] <= 0 || yes.Stats["FullDPS"] != yes.Stats["MinionSpecialDPS"] {
		t.Fatal(yes.Stats["FullDPS"], yes.Stats["MinionSpecialDPS"])
	}
	might := run("KurgalsLeash", "true")
	checkValues(t, might, map[string]float64{"MinionCommands": 2, "CommandMightUses": 2, "MinionMightSeconds": 8.75})
	if might.Stats["FullDPS"] <= run("KurgalsLeash", "false").Stats["FullDPS"] {
		t.Fatal("Не учтена мощь")
	}
}

func TestPowerIgniteAndCritical(t *testing.T) {
	run := func(key, crit, ignite string) calculation.Result {
		return powerModel(t, "Fireball", "Metadata/Items/Gem/SupportGem"+key, map[string]string{"critChance": crit, "igniteChance": ignite})
	}
	if run("ArbitersIgnition", "0", "0").Stats["ElementalArchonActivations"] != 0 {
		t.Fatal("Архонт без поджога")
	}
	r := run("ArbitersIgnition", "0", "100")
	checkValues(t, r, map[string]float64{"ElementalArchonActivations": 1, "ElementalArchonHits": r.Stats["Group1Strikes"] - 1})
	if run("Volatility", "0", "100").Stats["VolatilityGained"] != 0 {
		t.Fatal("Нестабильность без критических ударов")
	}
	r = run("Volatility", "100", "0")
	if r.Stats["VolatilityGained"] != 0 || !hasUnavailableIssue(r, "SupportGemVolatility") {
		t.Fatal("Недоступная поддержка добавила нестабильность или пропущена без сообщения")
	}
	if r.Stats["VolatilityExplosions"] != 0 {
		t.Fatal("Сработал взрыв от недоступной поддержки")
	}
}
