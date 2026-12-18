package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestReactionWeaver(t *testing.T) {
	f := fight{seconds: 10}
	f.hazards.delay = 1
	f.gems.gifts.trapEnd = 3
	f.gems.gifts.trapExtra = 1
	a := actionSeries{reaction: &reactionState{}, owner: &damageGroup{}}
	for _, n := range []int{0, 2, 1} {
		g := &damageGroup{link: &linkedAction{useStock: useStock{stock: n, next: 5}}}
		g.damage.Stats = map[string]float64{"TrapThrow": 1, "StoredUses": 2, "Cooldown": 5}
		a.hits = append(a.hits, g)
	}
	a.throwSocketed(&f)
	if len(f.hazards.pending) != 3 || a.owner.ready != 5 {
		t.Fatal(a.owner.ready, len(f.hazards.pending))
	}
	for i, index := range []int{1, 2, 1} {
		if f.hazards.pending[i].group != a.hits[index] || a.hits[index].link.stock != 0 {
			t.Fatal(i, index)
		}
	}
}
func TestReactionConversion(t *testing.T) {
	g := damageGroup{id: "Metadata/Items/Gems/SkillGemLightningArrow"}
	g.damage.Mods.Add("Damage.physical", modifier.Increase, 100, "test")
	s := map[string]float64{"PhysicalAverage": 100, "LightningAverage": 40, "AverageDamage": 140}
	g.damage.Stats = s
	g.shiftPhysical(1, 100)
	d := g.damage.Stats
	if d["PhysicalAverage"] != 0 || d["ColdAverage"] != 50 || d["LightningAverage"] != 40 || s["PhysicalAverage"] != 100 {
		t.Fatal(s, d)
	}
}
func TestReactionAsh(t *testing.T) {
	f := fight{seconds: 10}
	g := &damageGroup{}
	g.damage.Stats = map[string]float64{"AshOnHit": 100, "HitChance": 100}
	g.damage.Target.HitsPerUse = 1
	if f.flammabilityFactor(g) != 1 {
		t.Fatal("Пепел усилил свой собственный первый удар")
	}
	g.damage.Stats["AshOnHit"] = 0
	f.now = 3.9
	if f.flammabilityFactor(g) != 2 {
		t.Fatal("Пепел не подействовал")
	}
	f.now = 4
	if f.flammabilityFactor(g) != 1 {
		t.Fatal("Пепел продолжил действовать после 4 с")
	}
}
