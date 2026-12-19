package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestPerfectSquallSelectsProjectileFromRelease(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Greatbow", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/Bows/FourBow12", Weapon: [4]int{100, 100, 1000, 500},
	}})
	m.Items[0].Raw = "Rarity: UNIQUE\nWindripper\nGreatbow"
	skill := rotationGem("SkillGemPerfectSquall", 10)
	w.Gems = []gem{{ID: skill.ID}}
	m.Groups[0].Gems = []build.Gem{skill}
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 191, "AverageDamage": 191, "PerfectWindowMS": 150, "ChannelMinSeconds": .3,
	})
	m.Config["perfectTiming"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 253, "AverageDamage": 253, "PerfectRelease": 1, "SkillRadius": 15,
	})
	m.Groups[0].Gems[0].StatSet = 3
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 292, "AverageDamage": 292, "SkillRadius": 5,
		"SquallSmallProjectiles": 5, "SquallElementalGainPct": 60,
	})
	if r.Stats["FullDPS"] != 0 {
		t.Fatal("Показан DPS неподтверждённой серии попаданий")
	}
	m.Config["squallElement"] = build.ConfigValue{Value: "3"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"AverageDamage": 467, "LightningAverage": 175})
	m.Config["perfectTiming"] = build.ConfigValue{Value: "false"}
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Малый шквал появился без идеального выпуска")
	}
	m.Groups[0].Gems[0].StatSet = 1
	if modelResult(t, w, m).Stats["LightningAverage"] > 0 {
		t.Fatal("Обычная стрела получила стихийный урон шквала")
	}
	m.Items[0].Raw = "Greatbow"
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Обычный лук даровал Идеальный шквал")
	}
}
