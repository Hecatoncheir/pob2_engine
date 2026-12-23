package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestMultitrapThrow(t *testing.T) {
	w, m := trapModel(t, "ConcussiveTrap")
	group := &m.Groups[0]
	group.Gems = append(group.Gems, rotationGem("SupportGemMultitrap", 1))
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"StoredUses": 2, "Group1Uses": 2, "TrapsPerThrow": 3, "TrapsTriggered": 2, "TrapsOutsideTarget": 4, "AverageDamage": 56, "TrapLimit": 7})
	m.Config["trapsOnTarget"] = build.ConfigValue{Value: "6"}
	spread := modelResult(t, w, m)
	checkValues(t, spread, map[string]float64{"Group1Uses": 2, "TrapsTriggered": 6, "RotationManaSpent": r.Stats["RotationManaSpent"], "FullHitDPS": 3 * r.Stats["FullHitDPS"]})
}

func TestPatchTrapSupports(t *testing.T) {
	w, m := trapModel(t, "FreezingTrap")
	group := &m.Groups[0]
	group.Gems = append(group.Gems, rotationGem("SupportGemScatteredFragments", 1))
	checkValues(t, modelResult(t, w, m), map[string]float64{"FragmentMaxDistanceMetres": 9, "FragmentMinDistanceMetres": .1, "FragmentNormalDistribution": 1, "FragmentSpeedMorePct": 30, "FragmentSpeedVariationPct": 90})
	w, m = trapModel(t, "PoisonTrap")
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: "Metadata/Items/Gem/SupportGemToxicResidue", Enabled: true, Level: 1})
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"GasExplosionFlammabilityMorePct": 100, "ToxicResidue": 1, "ToxicResiduePoisonMorePct": 15})
}

func TestToxicResidueOnlyForProjectilesCrossingActiveGas(t *testing.T) {
	source := &damageGroup{}
	source.damage.Stats = map[string]float64{"ToxicResidue": 1, "ToxicResiduePoisonMorePct": 15}
	cloud := gasCloud{owner: source, weight: 1, start: 1, contact: 1, end: 3}
	p := poisonSeries{now: 2, clouds: []gasCloud{cloud, cloud}}
	g := &damageGroup{id: fireballID}
	g.damage.Stats = map[string]float64{"PhysicalAverage": 100, "HitChance": 100}
	if p.projectilePoison(g).Chance != 0 {
		t.Fatal("Нет условия прохождения через облако")
	}
	p.throughGas = true
	hit := p.projectilePoison(g)
	ref := g.damage
	ref.Mods.Add("PoisonChance", modifier.Base, 100, "test")
	base := ref.PoisonHit()
	if hit.Chance != 1 || base.DPS <= 0 || math.Abs(hit.DPS-1.15*base.DPS) > 1e-8 {
		t.Fatal(hit, base)
	}
	g.id = "Metadata/Items/Gems/SkillGemFireTrap"
	if p.projectilePoison(g).Chance != 0 {
		t.Fatal("Неснаряд получил яд")
	}
	g.id = fireballID
	for _, now := range []float64{0, 3} {
		p.now = now
		if p.projectilePoison(g).Chance != 0 {
			t.Fatal("Бонус за пределами времени жизни облака")
		}
	}
}

func TestPatchSkillLevelsAndQuality(t *testing.T) {
	m := build.Model{Class: "Sorceress", MainGroup: 1, Nodes: []int{35324}, WeaponSet: 1}
	for _, tc := range []struct {
		id   string
		want int
	}{{fireballID, 11}, {"Metadata/Items/Gems/SkillGemFireTrap", 11}, {"Metadata/Items/Gems/SkillGemIceNova", 10}} {
		m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{{ID: tc.id, Level: 10, Enabled: true}}}}
		r := calculation.Result{Stats: map[string]float64{}}
		got := withSpellLevels(m, &r)
		if got.Groups[0].Gems[0].Level != tc.want || m.Groups[0].Gems[0].Level != 10 {
			t.Fatal(tc, got.Groups[0].Gems[0])
		}
	}
	for _, q := range []int{10, 20} {
		r := calculation.Result{Stats: map[string]float64{}}
		g := build.Gem{ID: "Metadata/Items/Gem/SkillGemLivingBombPlayer", Quality: q, Level: 20}
		if !qualityFromAction(&r, g, "test") || math.Abs(r.Modifiers.Resolve("IgniteMagnitude", nil).Apply(100, modifier.Exact)-float64(100+q*3/2)) > 1e-8 || r.Modifiers.Resolve("Damage", nil).Known {
			t.Fatal(q, r.Modifiers)
		}
	}
}

func TestStormweaverRemovedNode(t *testing.T) {
	w, m := maceBuild(t)
	m.Class, m.ClassID, m.Ascendancy, m.AscendancyID = "Sorceress", 7, "Stormweaver", 1
	m.Nodes = []int{18849}
	r := modelResult(t, w, m)
	for _, issue := range r.Issues {
		if issue.Path == "tree.18849" {
			return
		}
	}
	t.Fatal("Нет предупреждения о перераспределении очков восхождения")
}
