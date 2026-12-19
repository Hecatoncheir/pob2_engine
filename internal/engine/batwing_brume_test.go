package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestBatwingBrumeStormPulsesAndStealth(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Winged Dagger", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/Daggers/FourDaggerUnique1", Weapon: [4]int{100, 100, 500, 500},
	}})
	const dagger = "Rarity: UNIQUE\nBelmund's Bane\nWinged Dagger"
	m.Items[0].Raw = dagger
	skill := rotationGem("SkillGemBatwingBrume", 10)
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["useEnemyArmour"] = build.ConfigValue{Value: "false"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2"}
	m.Config["batwingContact"] = build.ConfigValue{Value: "1"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 81, "Cooldown": 4, "SkillRadius": 22, "SkillEffectSeconds": 12,
		"BatStormEvasionMorePct": 29, "BatStormLimit": 2, "BatStormHitInterval": .33,
		"Group1Strikes": 3, "FullHitDPS": 121.5,
	})
	if !r.Modifiers.Resolve("CannotImpale", nil).Known {
		t.Fatal("Буря может наложить прокол")
	}
	m.Config["inBatwingStorm"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Evasion": math.Round(r.Stats["Evasion"] * 1.29)})
	delete(m.Config, "inBatwingStorm")
	m.Config["inStealth"] = build.ConfigValue{Value: "true"}
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 107, "SkillEffectSeconds": 18, "Cooldown": 4 / 1.1,
		"BatStormEvasionMorePct": 39, "FullHitDPS": 160.5,
	})
	m.Config["batwingContact"] = build.ConfigValue{Value: "0"}
	if modelResult(t, w, m).Stats["FullHitDPS"] > 0 {
		t.Fatal("Буря поражает цель вне области")
	}
	m.Items[0].Raw = "Winged Dagger"
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Обычный кинжал ошибочно даровал Летучий морок")
	}
}

func TestBatwingBrumeEvictsOldestStormAtLimit(t *testing.T) {
	g := &damageGroup{
		series: &attackSeries{bats: batStormSeries{limit: 2, contact: 12}},
		damage: native.SkillDamage{Stats: map[string]float64{"SkillEffectSeconds": 12, "BatStormHitInterval": .33}},
	}
	f := fight{seconds: 20}
	f.spawnBatStorm(g, 1)
	first := g.series.bats.live[0]
	f.now = 4
	f.spawnBatStorm(g, 1)
	second := g.series.bats.live[1]
	f.now = 8
	f.spawnBatStorm(g, 1)
	if len(g.series.bats.live) != 2 || g.series.bats.live[0] != second || first.end >= f.now {
		t.Fatal("Третья буря не заменила старейшую")
	}
}
