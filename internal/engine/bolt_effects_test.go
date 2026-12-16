package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func salvo(t *testing.T, names ...string) (*Workbench, build.Model) {
	t.Helper()
	w, m, _ := boltBuild(t)
	m.Groups = nil
	for _, name := range names {
		id := "Metadata/Items/Gem/SkillGem" + name
		w.Gems = append(w.Gems, gem{ID: id})
		m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{{ID: id, Level: 10, Enabled: true}}})
	}
	return w, m
}

func TestMergedFragments(t *testing.T) {
	w, m := salvo(t, "PermafrostBolts")
	one := modelResult(t, w, m)
	m.Config["boltFragments"] = build.ConfigValue{Value: "50"}
	m.Config["hitsPerUse"] = build.ConfigValue{Value: "5"}
	many := modelResult(t, w, m)
	checkValues(t, many, map[string]float64{"MergedFragments": 10, "Group1Strikes": 7, "FullDPS": one.Stats["FullDPS"] * 10, "RotationManaSpent": one.Stats["RotationManaSpent"]})
	assertDamageBins(t, many.CombatLog)
}

func TestBoltConditions(t *testing.T) {
	for _, tc := range []struct {
		name, key, stat string
		hits            float64
	}{
		{"FragmentationRounds", "enemyFrozen", "Group1FragmentationRoundsFreezeShatterPlayerStrikes", 7},
		{"GalvanicShards", "enemyShocked", "Group1ShockburstShardsExplosionPlayerStrikes", 7},
		{"PlasmaBlast", "plasmaWall", "Group1PlasmaBlastExplosionPlayerStrikes", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, m := salvo(t, tc.name)
			m.Config["shockChance"] = build.ConfigValue{Value: "0"}
			before := modelResult(t, w, m)
			m.Config[tc.key] = build.ConfigValue{Value: "true"}
			after := modelResult(t, w, m)
			if before.Stats[tc.stat] != 0 || after.Stats["FullDPS"] <= before.Stats["FullDPS"] {
				t.Fatal(before.Stats[tc.stat], before.Issues, after.Issues)
			}
			checkValues(t, after, map[string]float64{tc.stat: tc.hits, "RotationManaSpent": before.Stats["RotationManaSpent"]})
			assertDamageBins(t, after.CombatLog)
		})
	}
}

func TestBoltFreezeConsumption(t *testing.T) {
	w, m := salvo(t, "PermafrostBolts", "FragmentationRounds")
	m.Config["freezeThreshold"] = build.ConfigValue{Value: "1"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FreezeCount": 4, "Group2FragmentationRoundsFreezeShatterPlayerStrikes": 3})
	assertDamageBins(t, r.CombatLog)
}

func TestBoltDelays(t *testing.T) {
	w, m := salvo(t, "PlasmaBlast")
	checkValues(t, modelResult(t, w, m), map[string]float64{"BoltReloadSeconds": .8, "Group1FirstHitSeconds": 3.425, "Group1Uses": 2})
	w, m = salvo(t, "SiegeCascade")
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2.6"}
	r := modelResult(t, w, m)
	if r.Stats["Group1SiegeCascadeExplodePlayerStrikes"] != 0 || r.Stats["Group1Strikes"] != 1 {
		t.Fatal(r.Issues)
	}
	m.Config["enemyImmobilised"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 2 * r.Stats["FullDPS"]})
}

func TestBoltStormConsumption(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		hits      float64
	}{
		{"ShockburstRounds", "StormboltsChained", 6},
		{"ExplosiveShot", "StormboltsDetonated", 6},
	} {
		w, m := salvo(t, "StormblastBolts", tc.name)
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{tc.key: tc.hits, "Group1StormblastBoltsExplosionPlayerStrikes": tc.hits})
		assertDamageBins(t, r.CombatLog)
	}
}

func TestBoltRiven(t *testing.T) {
	w, m := salvo(t, "HighVelocityRounds")
	m.Config["enemyBrokenArmour"] = build.ConfigValue{Value: "true"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1HighVelocityRoundsArmourBrokenPlayerStrikes": 7, "RivenArmourHits": 6})
	if r.Stats["Group1Strikes"] != 0 {
		t.Fatal("Усиленный выстрел продублировал обычное попадание")
	}
	assertDamageBins(t, r.CombatLog)
}

func TestBoltCharging(t *testing.T) {
	w, m := salvo(t, "RapidShot", "IncendiaryShot")
	m.Config["initialHeat"] = build.ConfigValue{Value: "6"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"HeatGenerated": 4, "HeatSpent": 10, "Group2HeatedShots": 2})
	w, m = salvo(t, "CrossbowRequiem")
	if r := modelResult(t, w, m); r.Stats["FullDPS"] != 0 {
		t.Fatal("Время накопления меньше 30 с")
	}
	m.Config["initialAnguish"] = build.ConfigValue{Value: "100"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "20"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1RequiemActivations": 1})
	if r.Stats["Group1LastHitSeconds"] > 12 || r.Stats["RotationManaSpent"] != 0 {
		t.Fatal(r.Stats["Group1LastHitSeconds"], r.Issues)
	}
}

func TestBoltRain(t *testing.T) {
	w, m := salvo(t, "HailstormRounds")
	m.Config["initialHailBolts"] = build.ConfigValue{Value: "10"}
	m.Config["hailMinBolts"] = build.ConfigValue{Value: "8"}
	m.Config["hitsPerUse"] = build.ConfigValue{Value: "10"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 4, "Group1HailBoltsFired": 34, "Group1Strikes": 31, "RotationManaSpent": 276})
	assertDamageBins(t, r.CombatLog)
}

func TestDelayedBoltsKeepChildAttacks(t *testing.T) {
	f := fight{now: 1, seconds: 10}
	g := &damageGroup{}
	g.damage.Stats = map[string]float64{"AverageDamage": 100, "HitChance": 100, "AttackDamagePct": 100}
	g.damage.Target.HitsPerUse = 1
	child := &damageGroup{automatic: true, damage: g.damage}
	g.children = []*childAttack{{event: onAttackHit, chance: 1, delay: .5, hit: child}}
	f.queueAttack(scheduledAttack{hit: g, at: 1, factor: 1})
	f.queueAttack(scheduledAttack{hit: g, at: 2, factor: 1})
	f.releaseAttacks(false)
	if len(f.attacks) != 2 || f.attacks[0].hit != child || f.attacks[0].at != 1.5 || f.attacks[1].at != 2 {
		t.Fatal(f.attacks)
	}
	f.now = 1.5
	f.releaseAttacks(false)
	if child.strikes != 1 || len(f.attacks) != 1 {
		t.Fatal(child.strikes, len(f.attacks))
	}
}
