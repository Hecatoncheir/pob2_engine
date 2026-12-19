package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestMaligaroExtractionSelectsGrantAndOneHit(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items, baseItem{Name: "Ashen Staff", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/Staves/FourStaff1", Weapon: [4]int{100, 100, 1000, 500},
	}})
	const id = "Metadata/Items/Gems/SkillGemMaligarosPerfection"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Nodes = []int{42151}
	m.PassiveChoices = map[string]int{"42151": 15108}
	m.Items[0].Raw = "Wooden Club\nPhysical Damage: 100-100"
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "6"}
	m.Config["enemyImpales"] = build.ConfigValue{Value: "1"}

	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 18, "AverageDamage": 18, "MaligaroHits": 1,
		"MaligaroTargetsPerAttack": 4, "MaligaroImpaleLimit": 50, "ChannelBaseManaPerMinute": 806,
	})
	if !r.Modifiers.Resolve("CannotImpale", nil).Known || r.Stats["FullDPS"] > 0 {
		t.Fatal("Прокол или повторяемый DPS появился в оценке извлечения")
	}
	g := &m.Groups[0].Gems[0]
	g.Level, g.Quality, g.StatSet = 20, 20, 2
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 103, "AverageDamage": 103, "MaligaroHits": 1,
		"MaligaroTargetsPerAttack": 6, "ChannelBaseManaPerMinute": 1890,
	})
	if r.Stats["FullDPS"] > 0 {
		t.Fatal("Один осколок ошибочно включён в ротацию")
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "6.01"}
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Осколок выпущен после извлечения за пределами области")
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "6"}
	m.PassiveChoices["42151"] = 42117
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Другая награда «Большого ограбления» даровала умение")
	}
	m.PassiveChoices["42151"] = 15108
	m.Items[0].Raw = "Ashen Staff"
	if modelResult(t, w, m).Stats["AttackDamagePct"] > 0 {
		t.Fatal("Посох для чар прошёл проверку воинского оружия")
	}
}
