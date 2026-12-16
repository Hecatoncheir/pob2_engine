package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func pairedSwords(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := maceBuild(t)
	const prefix = "Metadata/Items/Weapons/OneHandWeapons/OneHandSwords/FourOneHandSword"
	sword := func(name, suffix string, hit, ms, crit int) baseItem {
		return baseItem{Name: name, Slots: []string{"Weapon 1", "Weapon 2"}, Item: clientmeta.Item{ID: prefix + suffix, Weapon: [4]int{hit, hit, ms, crit}}}
	}
	w.Items = []baseItem{sword("Shortsword", "1", 10, 650, 500), sword("Broadsword", "2", 20, 1300, 1000)}
	const id = "Metadata/Items/Gem/SkillGemPlayerDefaultSwordSword"
	w.Gems = []gem{{ID: id}}
	m.Groups[0].Gems = []build.Gem{{ID: id, Level: 10, Enabled: true}}
	m.Items = []build.Item{{ID: 1, Raw: w.Items[0].Name}, {ID: 2, Raw: w.Items[1].Name}}
	m.Slots = map[string]int{"Weapon 1": 1, "Weapon 2": 2}
	m.Config = map[string]build.ConfigValue{"enemyArmour": {Value: "0"}, "hitChance": {Value: "100"}, "rotationSeconds": {Value: "2"}}
	return w, m
}

func TestBasicHands(t *testing.T) {
	w, m := pairedSwords(t)
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1MainHandHits": 2, "Group1OffHandHits": 1, "Group1Uses": 3, "AverageDamage": 19 * 1.05, "OffHandAverageDamage": 38 * 1.1, "OffHandAttackSeconds": 1, "FullDPS": (2*19*1.05 + 38*1.1) / 2})
	assertDamageBins(t, r.CombatLog)
	m.Items[1].Raw += "\nAdds 10 to 10 Fire Damage"
	fire := modelResult(t, w, m)
	checkValues(t, fire, map[string]float64{"AverageDamage": 19 * 1.05, "OffHandAverageDamage": 57 * 1.1, "FullDPS": (2*19*1.05 + 57*1.1) / 2})
	assertDamageBins(t, fire.CombatLog)
	m.Items[0].Raw += "\nAdds 5 to 5 Cold Damage\nAdds 10 to 10 Lightning Damage to Attacks"
	both := modelResult(t, w, m)
	checkValues(t, both, map[string]float64{"AverageDamage": 48 * 1.05, "OffHandAverageDamage": 76 * 1.1})
	assertDamageBins(t, both.CombatLog)
	delete(m.Slots, "Weapon 2")
	if bad := modelResult(t, w, m); bad.Stats["FullDPS"] > 0 || len(messages(bad.Issues)) == 0 {
		t.Fatal("Нет проверки второй руки")
	}
}

func TestReadiedWaves(t *testing.T) {
	w, m := pairedSwords(t)
	m.Config["usedReadied"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 3, "Group1ReadiedWaves": 2, "Group1Strikes": 5, "FullDPS": (2*19*1.05 + 38*1.1 + 25*1.05 + 50*1.1) / 2})
	m.Config["onSandStance"] = build.ConfigValue{Value: "true"}
	m.Config["sandDiskContactSeconds"] = build.ConfigValue{Value: "0.3"}
	disk := modelResult(t, w, m)
	checkValues(t, disk, map[string]float64{"Group1ReadiedWaves": 0, "Group1ReadiedDiskHits": 4, "Group1Strikes": 7, "FullDPS": (2*19*1.05 + 38*1.1 + 2*(5*1.05+10*1.1)) / 2})
	assertDamageBins(t, disk.CombatLog)
	m.Config["onBloodStance"] = build.ConfigValue{Value: "true"}
	bad := modelResult(t, w, m)
	checkValues(t, bad, map[string]float64{"Group1ReadiedWaves": 0, "Group1ReadiedDiskHits": 0, "Group1Strikes": 3})
	if len(messages(bad.Issues)) == 0 {
		t.Fatal("Противоречивые условия")
	}
}
