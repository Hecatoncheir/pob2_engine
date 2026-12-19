package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestToxicPustuleKeepsBaseAndMaximumBurstSeparate(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Winged Dagger", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/Daggers/FourDaggerUnique1", Weapon: [4]int{100, 100, 1000, 500},
	}})
	const id = "Metadata/Items/Gems/SkillGemTriggeredToxicPustuleOnPoison"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	const dagger = "Winged Dagger\nTrigger Toxic Pustule when you Poison an enemy"
	m.Items[0].Raw = dagger
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["toxicPustuleTriggered"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 72, "AverageDamage": 72, "ToxicPustuleHits": 1,
		"ToxicPustuleDetonationSeconds": 15, "SkillRadius": 10, "ToxicPustulePoisonForMaximum": 1455,
	})
	if r.Stats["FullDPS"] > 0 || r.Modifiers.Resolve("PoisonChance", nil).Base != 100 {
		t.Fatal("Потерян гарантированный шанс отравить или добавлена ротация")
	}
	m.Groups[0].Gems[0].Level = 20
	m.Config["toxicPustulePoisonDamage"] = build.ConfigValue{Value: "17605"}
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 110, "AverageDamage": 440, "ToxicPustuleHits": 1,
		"SkillRadius": 25, "ToxicPustulePoisonForMaximum": 17605, "ToxicPustuleBurstMorePct": 300,
	})
	m.Config["toxicPustulePoisonDamage"] = build.ConfigValue{Value: "17604"}
	if modelResult(t, w, m).Stats["ToxicPustuleHits"] > 0 {
		t.Fatal("Промежуточный урон от яда рассчитан без кривой роста")
	}
	m.Config["toxicPustulePoisonDamage"] = build.ConfigValue{Value: "0"}
	m.Items[0].Raw = "Winged Dagger"
	if modelResult(t, w, m).Stats["ToxicPustuleHits"] > 0 {
		t.Fatal("Кинжал без свойства даровал гнойник")
	}
	m.Items[0].Raw = dagger
	m.Config["toxicPustuleTriggered"] = build.ConfigValue{Value: "false"}
	if modelResult(t, w, m).Stats["ToxicPustuleHits"] > 0 {
		t.Fatal("Гнойник взорвался без срабатывания")
	}
}
