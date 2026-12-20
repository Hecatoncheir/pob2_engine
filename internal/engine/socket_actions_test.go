package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestHandOfChayulaWindows(t *testing.T) {
	f := &fight{seconds: 14}
	f.gems.stats = map[string]float64{}
	hex := &blockHex{id: "DespairPlayer", duration: 4}
	hand := handEffects{hexes: []*blockHex{hex}}
	f.now = 2
	hand.onHit(f)
	if hex.active(1.9) || !hex.active(2) {
		t.Fatal(hex.windows)
	}
	f.now = 4
	hand.onHit(f)
	if !hex.active(6) || hex.active(8) || f.gems.stats["DespairPlayerActiveSeconds"] != 6 {
		t.Fatal(hex.windows, f.gems.stats)
	}
}

func TestCompanionHireling(t *testing.T) {
	h := &hireling{mana: 10, cost: 4, interval: 1}
	p := &fightingPet{hireling: h, rate: 1}
	if n := p.attacks(10); n != 2 {
		t.Fatal(n)
	}
	h.regen = 1
	if n := p.attacks(10); n != 4 {
		t.Fatal(n)
	}
	h.cost = 0
	h.recent = .2
	if n := p.attacks(3); n != 3.4 {
		t.Fatal(n)
	}
	h.interval = 8
	if n := p.attacks(25); n != 3 {
		t.Fatal(n)
	}
}

func TestCompanionSquireLevel(t *testing.T) {
	s := map[string]float64{}
	g := build.Gem{ID: squireGem, Level: 10, Quality: 20}
	hirelingAttributes(s, g, clientmeta.Actions(g.ID)[0].Root, 90, nil)
	if s["HirelingLevel"] != 89 || s["HirelingStr"] != 80 {
		t.Fatal(s)
	}
}

func TestMortarStock(t *testing.T) {
	h := &damageGroup{grenade: &useStock{stock: 1}}
	h.damage.Stats = map[string]float64{"StoredUses": 1, "Cooldown": 3, "MortarInterval": 1}
	a := &actionSeries{mortar: &mortarState{plan: &effigyPlan{}}, expires: 5, hits: []*damageGroup{h}}
	a.aimMortar(1)
	if a.next != 2 || a.mortar.firing != h || h.grenade.stock != 0 {
		t.Fatal(a.next)
	}
	a.aimMortar(2)
	if a.next != 4 || a.mortar.firing != nil {
		t.Fatal(a.next)
	}
	a.aimMortar(4)
	if a.next != 5 || a.mortar.firing != h {
		t.Fatal(a.next)
	}
	a.aimMortar(5)
	if a.next != 0 || a.mortar.firing != nil {
		t.Fatal(a.next)
	}
}

func TestMortarAlternate(t *testing.T) {
	a := &actionSeries{mortar: &mortarState{plan: &effigyPlan{}}, expires: 4}
	for _, delay := range []float64{1, .5} {
		h := &damageGroup{grenade: &useStock{stock: 1}}
		h.damage.Stats = map[string]float64{"StoredUses": 1, "Cooldown": 1, "MortarInterval": delay}
		a.hits = append(a.hits, h)
	}
	for i, want := range []float64{2, 2.5, 3.5, 4} {
		a.aimMortar(math.Max(1, a.next))
		if a.next != want || a.mortar.firing != a.hits[i%2] {
			t.Fatal(i, a.next)
		}
	}
}
