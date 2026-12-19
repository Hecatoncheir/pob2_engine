package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestBladeVortexExtractionNeedsImpaledTarget(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Winged Dagger", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/OneHandWeapons/Daggers/FourDaggerUnique1", Weapon: [4]int{100, 100, 1000, 500},
	}})
	const id = "Metadata/Items/Gems/SkillGemBladeVortex"
	w.Gems = []gem{{ID: id}}
	m.Items[0].Raw = "Winged Dagger"
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "6"}
	m.Config["enemyImpales"] = build.ConfigValue{Value: "1"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 15, "AverageDamage": 15, "BladeVortexDurability": 6,
		"ChannelBaseManaPerMinute": 697, "BladeVortexOrbitRadius": 15, "BladeVortexExtractionRadius": 60,
	})
	if !r.Modifiers.Resolve("CannotImpale", nil).Known || r.Stats["FullDPS"] > 0 {
		t.Fatal("Прокол или повторяемый DPS появился в оценке одного извлечения")
	}
	m.Groups[0].Gems[0].Level, m.Groups[0].Gems[0].Quality = 20, 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 21, "AverageDamage": 21, "BladeVortexDurability": 10, "ChannelBaseManaPerMinute": 1634,
	})
	m.Config["enemyDistance"] = build.ConfigValue{Value: "6.01"}
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Извлечение за пределами области")
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "6"}
	m.Config["enemyImpales"] = build.ConfigValue{Value: "0"}
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Извлечение без прокола на цели")
	}
	m.Config["enemyImpales"] = build.ConfigValue{Value: "1"}
	m.Groups[0].Gems[0].StatSet = 2
	display := modelResult(t, w, m)
	checkValues(t, display, map[string]float64{"BladeVortexDurability": 10})
	if display.Stats["AttackDamagePct"] > 0 {
		t.Fatal("Картинка клинка ошибочно рассчитана как удар оружием")
	}
	m.Groups[0].Gems[0].StatSet = 1
	m.Items[0].Raw = "Wooden Club"
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Булава прошла проверку кинжала")
	}
}
