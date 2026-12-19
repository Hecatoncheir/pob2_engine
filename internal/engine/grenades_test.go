package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"testing"
)

const grenadeID = "Metadata/Items/Gem/SkillGemExplosiveGrenade"

func grenadeBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m, _ := boltBuild(t)
	w.Gems = append(w.Gems, gem{ID: grenadeID})
	m.Groups = []build.Group{boltGroup(grenadeID)}
	m.Groups[0].Gems[0].Quality = 0
	return w, m
}
func TestGrenadeClock(t *testing.T) {
	w, m := grenadeBuild(t)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3.8"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 0, "Group1GrenadeExplosions": 0, "Group1GrenadesPending": 3, "RotationManaSpent": 135})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3.84"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1FirstHitSeconds": 3 + 1/1.2, "Group1GrenadeExplosions": 1, "Group1GrenadesPending": 2, "Group1UsesRemaining": 0})
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "10"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1GrenadeExplosions": 4, "Group1UsesRemaining": 1, "Group1Uses": 4, "RotationManaSpent": 180, "ConversionPct": 80, "AttackDamagePct": 613})
	m.Groups[0].Gems[0].Quality = 20
	m.WeaponSet = 2
	checkValues(t, modelResult(t, w, m), map[string]float64{"Cooldown": 5 / 1.2, "Group1Uses": 5, "Group1GrenadesPending": 1, "WeaponPhysicalMax": 16})
}
func TestGrenadeNeedsPayment(t *testing.T) {
	w, m := grenadeBuild(t)
	m.Config["initialMana"] = build.ConfigValue{Value: "0"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1UsesRemaining": 3, "Group1GrenadeExplosions": 0, "RotationManaSpent": 0})
}
func TestGrenadeTrigger(t *testing.T) {
	w, m := grenadeBuild(t)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3"}
	m.Groups = append(m.Groups, boltGroup(explosiveID))
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1GrenadeDetonations": 1, "Group1GrenadeExplosions": 1, "Group2Uses": 1})
	m.Groups[1] = boltGroup(glacialID)
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1GrenadeDetonations": 0, "Group1GrenadeExplosions": 0})
}
func TestIgnitedExplosion(t *testing.T) {
	w, m, _ := boltBuild(t)
	m.Config["enemyIgniteDPS"] = build.ConfigValue{Value: "1000"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 5, "IgnitedExplosionDPS": 250, "FullDPS": 263.9125})
	m.Config["enemyIgnited"] = build.ConfigValue{Value: "false"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"FullDPS": 13.9125})
}

func TestChildFuseStartsAtParentExplosion(t *testing.T) {
	w, m := grenadeBuild(t)
	const cluster = "Metadata/Items/Gem/SkillGemClusterGrenade"
	w.Gems = append(w.Gems, gem{ID: cluster})
	m.Groups[0] = boltGroup(cluster)
	m.Groups[0].Gems[0].StatSet = 2
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "6"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1FirstHitSeconds": 5 + 1/1.2, "Group1GrenadeExplosions": 1, "Group1GrenadeFuseSeconds": 5})
	g := &damageGroup{}
	g.damage.Stats = map[string]float64{"ChildFuseSeconds": 3, "GrenadeFuseSeconds": 5}
	f := fight{}
	f.launch(g, 1)
	f.advance(1)
	f.explodeGrenades(true)
	if len(f.grenades) != 1 || f.grenades[0].at != 4 || g.strikes != 0 || g.detonations != 1 {
		t.Fatal(f.grenades, g.strikes, g.detonations)
	}
	f.until(4)
	if len(f.grenades) != 0 || g.strikes != 1 || g.firstHit != 4 {
		t.Fatal(f.grenades, g.strikes, g.firstHit)
	}
}
