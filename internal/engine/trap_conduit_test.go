package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestTrapConduitLightningAfterTrap(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap")
	w.Items = append(w.Items, baseItem{Name: "Conduit Trap", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/Traps/FourTrap8", Weapon: [4]int{100, 100, 500, 1000},
	}})
	const id = "Metadata/Items/Gem/SkillGemTrapConduit"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Items[0].Raw = "Conduit Trap"
	g := build.Gem{ID: id, Enabled: true, Level: 10}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{g}})
	m.MainGroup = 2
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3.2"}
	m.Config["nearbyEnemies"] = build.ConfigValue{Value: "5"}
	m.Config["shockChance"] = build.ConfigValue{Value: "0"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"AttackDamagePct": 89, "Cooldown": 1, "ConduitChains": 2, "ConduitTargetRadius": 32,
		"Group2Uses": 2, "Group2LinkedHitDPS": 89, "FullHitDPS": 194,
	})
	delete(m.Config, "shockChance")
	if modelResult(t, w, m).Stats["FullHitDPS"] <= r.Stats["FullHitDPS"] {
		t.Fatal("Шок от Проводника не повлиял на последующие попадания")
	}
	m.Config["shockChance"] = build.ConfigValue{Value: "0"}
	m.Groups[1].Gems[0].Level = 20
	m.Groups[1].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 163, "ConduitChains": 3, "Group2Uses": 2, "Group2LinkedHitDPS": 163,
	})
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3.21"}
	if modelResult(t, w, m).Stats["Group2LinkedHitDPS"] > 0 {
		t.Fatal("Проводник достал цель вне радиуса")
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3.2"}
	m.Groups[0].Enabled = false
	if modelResult(t, w, m).Stats["Group2Uses"] > 0 {
		t.Fatal("Проводник запустился без срабатывания ловушки")
	}
	m.Groups[0].Enabled = true
	m.Items[0].Raw = "Clay Trap"
	if modelResult(t, w, m).Stats["Group2Uses"] > 0 {
		t.Fatal("Глиняная ловушка ошибочно даровала Проводник")
	}
}
