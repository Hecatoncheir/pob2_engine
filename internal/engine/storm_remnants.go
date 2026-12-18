package engine

func (b *stormRun) stormRemnant(mana bool, amount float64) bool {
	var allies, khatal bool
	if mana {
		allies = b.stats["ManaToAllies"] > 0
		khatal = b.stats["ManaKhatal"] > 0
	} else if b.orb != nil {
		allies = b.orb.bonus("RemnantToAllies") > 0
		khatal = b.orb.bonus("RemnantKhatal") > 0
	}
	if allies {
		count := b.stats["RemnantAllies"]
		b.out["StormAlliedPickups"] += count
		if mana {
			b.out["ManaAllyPotential"] += count * amount
		}
		if khatal {
			b.out["AllyKhatalPickups"] += count
		}
		return false
	}
	if khatal {
		b.shiftStormTimers(true)
		b.after(khatalLifetime, func() { b.shiftStormTimers(false) })
	}
	return true
}

func (b *stormRun) shiftStormTimers(gain bool) {
	k := &b.khatal
	before := b.out["KhatalCooldownPct"]
	if gain {
		k.grant(b.f.now, 1, b.out)
	} else {
		k.expire(b.f.now, b.out)
	}
	after := b.out["KhatalCooldownPct"]
	if after == before {
		return
	}
	shift := func(s *stormSkill, at float64) float64 {
		if s == nil {
			return at
		}
		base := cooldownBase(s.damageGroup)
		return scaleRemaining(b.f.now, at, (base+before)/(base+after))
	}
	for s, t := range b.ready {
		b.ready[s] = shift(s, t)
	}
	b.nextStorm = shift(b.storm, b.nextStorm)
	b.nextBolt = shift(b.bolt, b.nextBolt)
}

func (b *stormRun) stormCooldown(s *stormSkill) float64 {
	base := cooldownBase(s.damageGroup)
	return s.damage.Stats["Cooldown"] * base / (base + b.out["KhatalCooldownPct"])
}
