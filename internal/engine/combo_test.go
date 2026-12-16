package engine

import "testing"

func TestComboExpiryTracksLastHit(t *testing.T) {
	c := comboMeter{need: 4, timeout: 6}
	c.gain(1, 2)
	c.gain(4, 2)
	c.gain(8, 0)
	if !c.available(9.999) || c.available(10) || c.lost != 4 {
		t.Fatal(c)
	}
	c.gain(10, 1)
	if c.combo != 1 || c.expiry != 16 {
		t.Fatal(c)
	}
}

func TestComboExtraUse(t *testing.T) {
	c := comboMeter{need: 10, timeout: 6, extra: 1, window: 10}
	c.gain(1, 10)
	if c.spend(2) != 10 || !c.available(10) {
		t.Fatal(c)
	}
	other := c
	if other.available(12) {
		t.Fatal(other)
	}
	c.gain(9, 3)
	if c.spend(10) != 0 || c.available(10) {
		t.Fatal(c)
	}
	if c.combo != 3 || c.reused != 1 || c.spent != 10 || c.deadline != 12 {
		t.Fatal(c)
	}
	c.gain(11, 7)
	if !c.available(11) || c.spend(11) != 10 || c.remaining != 1 {
		t.Fatal(c)
	}
}

func TestComboPayment(t *testing.T) {
	g := damageGroup{bell: &tempestBell{comboMeter: comboMeter{need: 4, timeout: 6, extra: 1, window: 10}}}
	g.bell.gain(0, 4)
	f := fight{seconds: 14}
	g.damage.Stats = map[string]float64{"ManaCost": 5}
	if f.pay(&g) || g.bell.combo != 4 || g.bell.remaining != 0 {
		t.Fatal(g.bell)
	}
	f.mana.current = 10
	if !f.pay(&g) || g.bell.combo != 0 || g.bell.remaining != 1 {
		t.Fatal(g.bell)
	}
	g.bell.gain(2, 3)
	f.now = 3
	if !f.pay(&g) || f.mana.current != 0 || g.support.combo != 4 || g.bell.combo != 3 {
		t.Fatal(g.bell)
	}
}
