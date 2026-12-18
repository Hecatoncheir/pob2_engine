package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestFallingHammerBudget(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gem/SkillGemHammerOfTheGods"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems[0].ID = id
	m.Config = map[string]build.ConfigValue{"initialGlory": {Value: "19"}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1GloryRequired": 20, "Group1Uses": 0, "FullDPS": 0})
	m.Config["initialGlory"] = build.ConfigValue{Value: "20"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1GlorySpent": 20, "Group1Uses": 1, "FullDPS": 0})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "10"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FallingImpacts": 1, "Group1GlorySpent": 20, "Group1Uses": 1, "ImpactDelaySeconds": 2.5})
	if r.Stats["FullDPS"] <= 0 {
		t.Fatal("Молот не нанёс урон после падения")
	}
}

func TestSeparateGlory(t *testing.T) {
	var f fight
	g, source := &damageGroup{}, &damageGroup{}
	f.conditional = []*damageGroup{g}
	g.damage.Stats = map[string]float64{"GloryFromStun": 1, "GloryFromShock": 1}
	f.charges.enemyPower = 5
	g.support.combat.need = 20
	f.actionGlory(g, "Stun")
	f.actionGlory(source, "Stun")
	f.now = .49
	f.actionGlory(source, "Shock")
	if g.support.combat.current != 5 {
		t.Fatal("Интервал получения славы не учтён")
	}
	f.now = .5
	f.actionGlory(source, "Shock")
	if g.support.combat.current != 6 {
		t.Fatal("Шок даёт фиксированное количество славы")
	}
}

func TestDemonAndGuard(t *testing.T) {
	w, m := rotationModel(t)
	a := build.Gem{ID: "Metadata/Items/Gem/SkillGemAscendancyDemonForm", Level: 10, Enabled: true}
	support := build.Gem{ID: "Metadata/Items/Gem/SupportGemHelbrymsHide", Level: 1, Enabled: true}
	w.Gems = append(w.Gems, gem{ID: a.ID}, gem{ID: support.ID})
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "10"}}
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{a}}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 1, "DemonShifts": 1, "DemonSeconds": 9, "DemonLifeLost": 146.4, "DemonflamePeak": 9, "DemonCastSpeedPct": 18})
	m.Config["initialLife"] = build.ConfigValue{Value: "10"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"DemonReversions": 1, "DemonLifeLost": 9, "RotationLifeRemaining": 1})
	delete(m.Config, "initialLife")
	m.Config["physicalHit"] = build.ConfigValue{Value: "30"}
	m.Config["incomingInterval"] = build.ConfigValue{Value: "0.5"}
	m.Groups[0].Gems = append(m.Groups[0].Gems, support)
	guarded := modelResult(t, w, m)
	stored := guarded.Stats["ComposureStored"]
	if stored <= 0 || guarded.Stats["ComposureGuard"] != math.Floor(.5*stored) || guarded.Stats["ComposureAbsorbed"] <= 0 {
		t.Fatal(stored, guarded.Issues)
	}
}

func TestDemonIntervals(t *testing.T) {
	v := demonState{owner: &damageGroup{}, start: 1, loss: 3, limit: 10}
	if v.exposure(3.5) != 2 || v.exposure(12) != 55 || v.exposure(13) != 65 {
		t.Fatal("Неверное накопление расхода до предела или после него")
	}
	if math.Abs(v.untilEmpty(1, 10, 3)-3) > 1e-6 {
		t.Fatal("Неверная граница выхода из формы")
	}
}

func TestTasalioReset(t *testing.T) {
	var f fight
	f.gems.stats = map[string]float64{}
	var g damageGroup
	g.damage.Stats = map[string]float64{"PerfectWindowMS": 800}
	g.damage.Mods.Add("TasalioGain", modifier.Base, 1, "test")
	for _, want := range []float64{1.15, 1.3, 1.45, 1.45} {
		if got := f.tasalio(&g, true); math.Abs(got-want) > 1e-8 {
			t.Fatal(got)
		}
	}
	if f.gems.stats["TasalioNextWindowMS"] != 100 {
		t.Fatal("Длительность окна")
	}
	f.tasalio(&damageGroup{}, false)
	if f.gems.guardEffects.rhythm != 0 {
		t.Fatal("Неидеальное применение должно сбрасывать ритм")
	}
}

func TestParryBoostAndLightningRod(t *testing.T) {
	var f fight
	f.gems.stats = map[string]float64{}
	var g damageGroup
	g.damage.Mods.Add("ParryBoosts", modifier.Base, 1, "test")
	g.damage.Mods.Add("ParryBoostCooldown", modifier.Base, 2000, "test")
	g.damage.Mods.Add("ParryBoostMS", modifier.Base, 8000, "test")
	f.consumedParry(&g, 1)
	f.now = 1
	f.consumedParry(&g, 1)
	if f.gems.stats["ParryBoostsGained"] != 1 {
		t.Fatal("Повторное усиление во время перезарядки")
	}
	g.id = "Metadata/Items/Gem/SkillGemHammerOfTheGods"
	if !f.nextParryBoost(&g) || f.nextParryBoost(&g) {
		t.Fatal("Усилен должен быть один удар")
	}
	f.gains.rod.start(1, 10, 25000, 20)
	f.now = 3
	f.removeRod()
	if f.conductiveTarget() || f.gains.rod.uptime != 2 {
		t.Fatal("Стержень остался после электризации")
	}
}
