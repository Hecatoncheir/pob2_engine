package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

func TestSpectralVolleyTiming(t *testing.T) {
	v := spectralVolley{limit: 2, wait: 2, interval: .75}
	v.store(1, spectralShot{factor: 3, charged: true})
	v.store(2, spectralShot{factor: 1})
	v.store(3, spectralShot{factor: 9})
	if _, ok := v.pop(3.9); ok || v.boundary(8) != 4 || v.skipped != 1 {
		t.Fatal(v)
	}
	first, ok := v.pop(4)
	if !ok || !first.charged || first.factor != 3 {
		t.Fatal(first)
	}
	v.store(4.5, spectralShot{factor: 2})
	if _, ok := v.pop(4.7); ok {
		t.Fatal("Пропущен интервал")
	}
	second, ok := v.pop(4.75)
	if !ok || second.charged || second.factor != 1 || v.boundary(10) != 6.5 {
		t.Fatal(v)
	}
	third, ok := v.pop(6.5)
	if !ok || third.factor != 2 || v.stored != 3 || v.fired != 3 {
		t.Fatal(v)
	}
}

func TestSpectralShotsBeforeEnd(t *testing.T) {
	w, m := arrowModel(t, "IceShot")
	m.Level = 90
	base := modelResult(t, w, m)
	checkValues(t, base, map[string]float64{"Group1Uses": 11})
	cases := []struct {
		id                       string
		n, stored, fired, weight float64
	}{
		{"Gems/SupportGemSpectralTwinshot", 1, 11, 10, 21 * .7},
		{"Gem/SupportGemSpectralVolley", 5, 8, 5, 11 + 5*.8},
		{"Gems/SupportGemSpectralStaggershot", 10, 10, 0, 11},
	}
	for _, c := range cases {
		id := "Metadata/Items/" + c.id
		w.Gems = append(w.Gems, gem{ID: id})
		m.Groups[0].Gems = append(m.Groups[0].Gems[:1], build.Gem{ID: id, Level: 1, Enabled: true})
		r := modelResult(t, w, m)
		checkValues(t, r, map[string]float64{
			"Group1SpectralLimit": c.n, "Group1SpectralFired": c.fired, "Group1SpectralStored": c.stored,
			"Group1SpectralPending": c.stored - c.fired, "Group1Uses": 11, "Group1Strikes": 11 + c.fired,
			"FullDPS": base.Stats["FullDPS"] * c.weight / 11,
		})
		assertDamageBins(t, r.CombatLog)
	}
}

func TestSpectralSpearDoesNotSpendTwice(t *testing.T) {
	var f fight
	f.charges.pools[frenzy].current = 2
	v := &spectralVolley{}
	g := &damageGroup{spectral: v}
	if !f.chargeSpear(g) || !v.charged {
		t.Fatal(v)
	}
	v.firing = true
	if !f.chargeSpear(g) || f.charges.pools[frenzy].current != 1 {
		t.Fatal("Повторная трата заряда")
	}
	v.charged = false
	if f.chargeSpear(g) {
		t.Fatal("Полученный после броска заряд не относится к сохранённому копью")
	}
}

func TestRicochetTransfer(t *testing.T) {
	for _, order := range [][]string{{"TerrainInstead", "AdditionalProjectiles"}, {"AdditionalProjectiles", "TerrainInstead"}} {
		r := calculation.Result{Stats: map[string]float64{}}
		a := supportAction{r: &r}
		for _, k := range order {
			flat(k)(a, 2)
		}
		transferProjectiles(a)
		if r.Stats["ExpectedTerrainChains"] != 2 || r.Stats["ExpectedProjectiles"] != 1 || r.Modifiers.Resolve("AdditionalProjectiles", nil).Base != 0 {
			t.Fatal(r.Stats)
		}
	}
}
