package engine

// Серия дисков из условий использует общий предел и таймер клинков от поддержек.
type windSeries struct {
	damage, interval float64
	count, next      int
}

func (v *windSeries) at() float64 { return float64(v.next) * v.interval }

func (f *fight) addDiskWinds() {
	v := f.winds
	if v == nil {
		return
	}
	w := &f.rewards.wind
	for v.next < v.count && v.at() <= f.now+timeEpsilon {
		v.next++
		if w.owner != nil && len(w.damage) < 10 {
			w.damage = append(w.damage, .2*v.damage)
			w.expires = f.now + 2
		}
	}
}

func (f *fight) activateWinds(g *damageGroup) {
	n := f.rewards.wind.activate(f, g.damage.Stats["RendingDashWindMorePct"])
	if n == 0 {
		return
	}
	f.gems.add("RendingDashBladesActivated", float64(n))
	g.dash.blades += n
	if limit := int(g.damage.Stats["RendingDashWindsPerUse"]); limit > 0 && g.dash.blades >= limit {
		g.dash.blades -= limit
		g.ready = f.now
		f.gems.add("RendingDashCooldownsRecovered", 1)
	}
}
