package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestBloodNovaUsesLifeFlaskAndCurrentLife(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, flaskBases()...)
	w.Items = append(w.Items, baseItem{Name: "Heavy Belt", Slots: []string{"Belt"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Belts/FourBelt9",
	}})
	const id = "Metadata/Items/Gems/SkillGemTriggeredBloodNovaFromLifeFlask"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Level = 90
	m.Items = append(m.Items, build.Item{ID: 3, Raw: "Heavy Belt\nTrigger Blood Nova when you use a Life Flask"},
		build.Item{ID: 4, Raw: "Lesser Life Flask"})
	m.Slots["Belt"], m.Slots["Flask 1"] = 3, 4
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["lifeFlaskUsed"] = build.ConfigValue{Value: "true"}
	m.Config["initialLife"] = build.ConfigValue{Value: "400"}

	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 191, "AverageDamage": 191, "HitChance": 100, "BloodNovaHits": 1,
		"BloodNovaLifeConsumed": 100, "SkillRadius": 25, "Cooldown": 4,
	})
	if r.Modifiers.Resolve("CritChance", nil).Base != flaskBloodNovaCrit {
		t.Fatal("Шанс критического удара кольца крови взят из оружия")
	}
	if r.Stats["FullDPS"] > 0 {
		t.Fatal("Однократное срабатывание включено в DPS ротации")
	}
	delete(m.Slots, "Weapon 1")
	m.Config["initialLife"] = build.ConfigValue{Value: "200"}
	m.Groups[0].Gems[0].Level = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 312, "AverageDamage": 156, "BloodNovaLifeConsumed": 50,
	})
	m.Config["lifeFlaskUsed"] = build.ConfigValue{Value: "false"}
	if modelResult(t, w, m).Stats["BloodNovaHits"] > 0 {
		t.Fatal("Срабатывание без использования флакона")
	}
	m.Config["lifeFlaskUsed"] = build.ConfigValue{Value: "true"}
	delete(m.Slots, "Belt")
	if modelResult(t, w, m).Stats["BloodNovaHits"] > 0 {
		t.Fatal("Срабатывание без свойства пояса")
	}
}
