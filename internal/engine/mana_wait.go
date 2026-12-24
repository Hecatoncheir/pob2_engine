package engine

import "github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"

// Для одиночного ручного умения можно вычислить момент готовности
// без холостых попыток на каждом такте применения.
func (f *fight) waitMana(g *damageGroup) bool {
	if f.freeAffinitySpell(g) {
		return true
	}
	if g.blades != nil && f.waitForMana {
		return f.waitBladeMana(g)
	}
	p := &f.mana
	cost := f.manaPrice(g)
	if !f.waitForMana || cost > p.cap || p.regen <= p.loss || len(p.effects) > 0 || cost <= p.current+1e-9 {
		return true
	}
	start := f.now
	until := min(start+(cost-p.current)/(p.regen-p.loss), f.seconds)
	if ready := f.passive.affinity.nextSpell; ready > start && clientmeta.IsSpell(g.id) {
		until = min(until, ready)
	}
	f.until(until)
	f.manaWait += f.now - start
	return !f.dead && f.now+1e-9 < f.seconds
}

// Сильнейший эффект похищения действует до собственного срока.
// После его окончания пересчитываем скорость. Накопленная мана не теряется.
func (f *fight) waitBladeMana(g *damageGroup) bool {
	p := &f.mana
	cost := f.manaPrice(g)
	if cost > p.cap {
		return true
	}
	for !f.dead && cost > p.current+1e-9 && f.now < f.seconds && f.steps < eventLimit {
		effect := p.strongest(f.now)
		rate := p.regen + effect.rate - p.loss
		if rate <= 0 {
			return true
		}
		start := f.now
		target := start + (cost-p.current)/rate
		if effect.rate > 0 {
			target = min(target, effect.end)
		}
		target = f.hazards.boundary(target)
		if target+g.attackTime() > f.seconds+1e-9 {
			target = f.seconds
		}
		if target <= start {
			return true
		}
		f.until(target)
		f.manaWait += f.now - start
	}
	return !f.dead && f.now+1e-9 < f.seconds
}
