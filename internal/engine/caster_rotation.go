package engine

import "fmt"

func (f *fight) casterBoundary(limit float64) float64 {
	for _, c := range f.casters {
		if c.ready > f.now {
			limit = min(limit, c.ready)
		}
	}
	return limit
}

func (f *fight) castMinions() {
	for _, c := range f.casters {
		if c.ready <= f.now+timeEpsilon {
			c.step(f)
		}
	}
}

// Мана списывается при старте. Попадание относится к концу сотворения,
// даже если в этот момент персонаж занят собственным действием.
func (c *spellCaster) step(f *fight) {
	if c.remaining > 0 {
		c.complete(f)
		if c.remaining > 0 {
			return
		}
	}
	if f.now+timeEpsilon >= f.seconds {
		return
	}
	g := c.spells[c.next]
	if g.ready > f.now+timeEpsilon {
		c.ready = g.ready
		return
	}
	s := g.damage.Stats
	cost := s["ManaCost"]
	if cost > f.mana.current+timeEpsilon {
		c.waitMana(f, g, cost)
		return
	}
	f.mana.spend(cost)
	s["CasterStarts"]++
	g.ready = f.now + s["Cooldown"]
	c.remaining = 1 + int(s["SpellEchoes"])
	if s["SpellEchoes"] == 0 && g.proc.take(min(100, s["EchoChance"])/100) > 0 {
		c.remaining++
	}
	c.ready = f.now + 1/s["Speed"]
	f.record(g, "use", 0, 0)
}

// Повтор занимает полное время сотворения без новой оплаты.
func (c *spellCaster) complete(f *fight) {
	g := c.spells[c.next]
	g.strikes++
	g.weight++
	if g.damage.Stats["CasterStarts"] > g.uses {
		g.uses++
	}
	f.record(g, "hit", 1, 0)
	c.remaining--
	if c.remaining > 0 {
		c.ready = f.now + 1/g.damage.Stats["Speed"]
		return
	}
	c.next = (c.next + 1) % len(c.spells)
}

func (c *spellCaster) waitMana(f *fight, g *damageGroup, cost float64) {
	s := g.damage.Stats
	s["CasterManaWaits"]++
	f.record(g, "skip", 0, 0)
	// Ждём следующее восстановление. Без постоянного притока возможны
	// разовые источники маны, поэтому повторяем попытку через время чар.
	wait := 1 / s["Speed"]
	if cost > f.mana.cap {
		c.ready = f.seconds
		f.poolMisses++
		return
	}
	if rate := f.mana.regen - f.mana.loss; rate > 0 {
		wait = (cost - f.mana.current) / rate
	}
	c.ready = f.now + max(wait, 1e-6)
	if c.ready >= f.seconds {
		f.poolMisses++
	}
}

func (g *damageGroup) casterKey() string {
	return fmt.Sprintf("Group%dCasterSlot%d", g.index, g.casterSlot)
}

func (g *damageGroup) reportCaster(s map[string]float64, seconds float64) {
	g.rate = g.strikes / seconds
	group := fmt.Sprintf("Group%d", g.index)
	s[group+"Uses"] += g.uses
	s[group+"Strikes"] += g.strikes
	key := g.casterKey()
	s[key+"Starts"] = g.damage.Stats["CasterStarts"]
	s[key+"Uses"] = g.uses
	s[key+"Hits"] = g.strikes
	s[key+"ManaCost"] = g.damage.Stats["ManaCost"]
	s[key+"ManaWaits"] = g.damage.Stats["CasterManaWaits"]
	s[key+"CastSeconds"] = 1 / g.damage.Stats["Speed"]
	s[key+"AverageDamage"] = g.damage.Stats["AverageDamage"]
}
