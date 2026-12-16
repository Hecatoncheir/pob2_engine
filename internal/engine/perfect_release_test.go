package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestPerfectStrikeTimingAndCost(t *testing.T) {
	w, m := maceBuild(t)
	const id = "Metadata/Items/Gem/SkillGemPerfectStrike"
	w.Gems = []gem{{ID: id}}
	m.Groups = []build.Group{boltGroup(id)}
	m.Groups[0].Gems[0].Level = 10
	m.Config = map[string]build.ConfigValue{
		"hitChance":             {Value: "100"},
		"perfectTiming":         {Value: "false"},
		"supportChannelSeconds": {Value: "2"},
	}
	plain := modelResult(t, w, m)
	checkValues(t, plain, map[string]float64{"AttackDamagePct": 211, "ChannelBaseManaPerMinute": 1073, "PerfectWindowMS": 300, "Group1PerfectReleases": 0, "ManaCost": 35})
	m.Config["perfectTiming"] = build.ConfigValue{Value: "true"}
	timed := modelResult(t, w, m)
	checkValues(t, timed, map[string]float64{"AttackDamagePct": 695, "ManaCost": 35, "Group1PerfectReleases": 5})
	if timed.Stats["FullDPS"] <= plain.Stats["FullDPS"] {
		t.Fatal(timed.Issues)
	}
	assertDamageBins(t, timed.CombatLog)
	m.Slots["Weapon 2"] = 2
	paired := modelResult(t, w, m)
	if paired.Stats["FullDPS"] <= timed.Stats["FullDPS"] {
		t.Fatal(paired.Issues)
	}
}

func TestPerfectionBuffExpiration(t *testing.T) {
	var b perfectionBuff
	for i := range 4 {
		b.release(float64(i), true, 1)
	}
	if b.peak != 3 || b.factor(10) != 1.24 || b.factor(11) != 1.16 {
		t.Fatal(b)
	}
	b.release(11, true, 0)
	if b.factor(11) != 1.16 {
		t.Fatal("Умение без поддержки не продлевает заряды")
	}
	b.release(11, false, 0)
	if b.factor(11) != 1 || b.lost != 2 {
		t.Fatal("Промах по времени не сбросил усиление", b)
	}
}

func TestFrozenShotRequiresContact(t *testing.T) {
	f := fight{}
	v := timedRelease{initialFreeze: true}
	if f.useFrozenShot(&v, 0) || !f.useFrozenShot(&v, 1) || f.useFrozenShot(&v, 1) {
		t.Fatal("Повторное расходование одной заморозки")
	}
	f.frost.until = 4
	if !f.useFrozenShot(&v, 1) || f.useFrozenShot(&v, 1) {
		t.Fatal("Не учтена повторная заморозка")
	}
}

func TestBellWindowAndShock(t *testing.T) {
	b := tempestBell{comboMeter: comboMeter{combo: 3, need: 4, timeout: 6, expiry: 6}, duration: 6}
	if b.ready(0) || b.nextUse(0, 0, 10) != 10 {
		t.Fatal("Установка без комбо")
	}
	b.combo++
	if !b.ready(0) {
		t.Fatal("Набрано полное комбо")
	}
	b.spend(0)
	b.place(1)
	b.gain(2, 4)
	if b.ready(6.99) || !b.ready(7) || b.nextUse(2, 3, 10) != 7 {
		t.Fatal("Колокол заменён до окончания действия")
	}
	stats := map[string]float64{"ShockedGroundActiveSeconds": 5, "RotationSeconds": 10}
	shock := clientmeta.Ailments().ShockPct
	if math.Abs(groundShock(0, stats)-shock*.5) > 1e-8 || groundShock(shock+5, stats) != shock+5 {
		t.Fatal("Ошибочное сложение шока")
	}
}
