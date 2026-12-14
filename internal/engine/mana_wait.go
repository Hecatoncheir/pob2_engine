package engine

// Для одиночного ручного умения можно вычислить момент готовности
// без холостых попыток на каждом такте применения.
func (f *fight) waitMana(g *damageGroup) bool {
	p := &f.mana
	cost := g.damage.Stats["ManaCost"]
	if !f.waitForMana || cost > p.cap || p.regen <= 0 || len(p.effects) > 0 || cost <= p.current+1e-9 {
		return true
	}
	start := f.now
	until := start + (cost-p.current)/p.regen
	if until+g.attackTime() > f.seconds+1e-9 {
		until = f.seconds
	}
	f.until(until)
	f.manaWait += f.now - start
	return f.now+1e-9 < f.seconds
}
