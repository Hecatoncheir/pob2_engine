package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func ammoBuild(t *testing.T, name string) (*Workbench, build.Model) {
	t.Helper()
	w, m, _ := boltBuild(t)
	const main = "Metadata/Items/Gem/SkillGemArmourPiercingRounds"
	id := "Metadata/Items/Gem/SupportGem" + name
	w.Gems = append(w.Gems, gem{ID: main}, gem{ID: id, Support: true})
	m.Groups = []build.Group{boltGroup(main)}
	m.Groups[0].Gems[0].Quality = 0
	m.Groups[0].Gems[0].Level = 10
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: id, Level: 1, Enabled: true})
	return w, m
}

func TestReloadOnStun(t *testing.T) {
	w, m := ammoBuild(t, "AutoReload")
	m.Config["thresholdMode"] = build.ConfigValue{Value: "manual"}
	if len(messages(modelResult(t, w, m).Issues)) == 0 {
		t.Fatal("Не указан порог оглушения")
	}
	m.Config["enemyHeavyStunThreshold"] = build.ConfigValue{Value: "1"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 62, "Group1BoltReloads": 1, "Group1StunReloads": 62, "Group1BoltsFromStuns": 62})
	assertDamageBins(t, r.CombatLog)
	m.Config["enemyHeavyStunThreshold"] = build.ConfigValue{Value: "1000000"}
	normal := modelResult(t, w, m)
	checkValues(t, normal, map[string]float64{"Group1Uses": 48, "Group1BoltReloads": 3})
	if normal.Stats["Group1StunReloads"] != 0 {
		t.Fatal("Перезарядка без оглушения")
	}
}

func TestRollReload(t *testing.T) {
	w, m := ammoBuild(t, "CombatReload")
	m.Config["battleScenario"] = build.ConfigValue{Value: "custom"}
	empty := modelResult(t, w, m)
	if len(messages(empty.Issues)) == 0 || empty.Stats["Group1Uses"] != 0 {
		t.Fatal("При запрете ручной зарядки не должно быть выстрелов без кувырка")
	}
	m.Config["reloadRollSeconds"] = build.ConfigValue{Value: "0.4"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 40, "Group1BoltCount": 19, "Group1BoltReloads": 0, "Group1ReloadRolls": 10, "Group1BoltsOnRoll": 4, "Group1ShotsPerLoad": 4})
	assertDamageBins(t, r.CombatLog)
}

func TestKillBoltStocks(t *testing.T) {
	w, m := ammoBuild(t, "AmmoConservationFour")
	m.Config["crossbowKills"] = build.ConfigValue{Value: "20"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 51, "Group1BoltsFromKills": 4})
	// При разных магазинах один болт идёт в каждый, но не сверх вместимости.
	active := &damageGroup{index: 1, damage: native.SkillDamage{Stats: map[string]float64{"BoltCount": 3}}}
	other := &damageGroup{index: 2, damage: native.SkillDamage{Stats: map[string]float64{"BoltCount": 1}}}
	f := fight{seconds: 8, now: 4, magazine: magazine{group: 1, left: 2}, ammo: ammoEvents{kills: 8, stocks: []*damageGroup{active, other}}}
	source := &damageGroup{damage: native.SkillDamage{Target: native.Target{HitsPerUse: 1}, Stats: map[string]float64{"HitChance": 100, "BoltOnKillChance": 25}}}
	f.loadOnKills(source)
	f.now = 8
	f.loadOnKills(source)
	if f.magazine.left != 3 || active.stock.onKill != 1 || other.stock.free != 1 {
		t.Fatal(f.magazine, active.stock, other.stock)
	}
	if !f.loadBolt(other) || f.magazine.group != 2 || f.magazine.left != 1 || other.stock.free != 0 {
		t.Fatal("Не использован накопленный болт")
	}
}
