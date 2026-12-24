package native

// HitParts сохраняет составляющие урона после применения защиты цели.
type HitParts [len(hitTypes)]float64

func (p HitParts) Total() float64 {
	return p[physical] + p[fire] + p[cold] + p[lightning] + p[chaos]
}

func (p HitParts) Chaos() float64 { return p[chaos] }

func (p HitParts) Physical() float64 { return p[physical] }

func (p *HitParts) Add(element string, value float64) {
	for i, name := range hitTypes {
		if element == name {
			p[i] += value
			return
		}
	}
}

func (p *HitParts) AddScaled(src HitParts, scale float64) {
	for i, v := range src {
		p[i] += v * scale
	}
}

func (p HitParts) ByType(yield func(string, float64) bool) {
	for i, amount := range p {
		if amount > 0 && !yield(hitTypes[i], amount) {
			return
		}
	}
}

func (d SkillDamage) hitParts() HitParts {
	var parts HitParts
	parts[physical] = d.physicalHit() * (1 + d.Mods.Resolve("PinnedPhysicalTaken", nil).Base/100)
	for i, element := range hitTypes[1:] {
		if avg, ok := d.Stats[element+"Average"]; ok {
			parts[i+1] = avg * d.mitigation(element, true) * (1 + d.Mods.Resolve(element+"Taken", nil).Base/100)
		}
	}
	if pct := d.Mods.Resolve("MarkedCriticalTaken", nil).Base; pct > 0 {
		crit, bonus := d.Stats["CritChance"], d.Stats["CritBonus"]
		fraction := crit * (100 + bonus) / max(1, 10000+crit*bonus)
		for i := range parts {
			parts[i] *= 1 + pct*fraction/100
		}
	}
	if d.Target.OpenWeakness {
		// GameConstants.OpenWeaknessInherentDamageBonus (Steam 27615557).
		for i := range parts {
			parts[i] *= 1.2
		}
	}
	return parts
}

func (d SkillDamage) DirectParts() HitParts {
	parts := d.hitParts()
	rate := d.ExpectedHits()
	for i := range parts {
		parts[i] *= rate
	}
	return parts
}
