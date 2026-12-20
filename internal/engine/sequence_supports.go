package engine

import "slices"

// Оплата и завершение применения принадлежат умению. Его удары делят
// перезарядку и накопленную вероятность, но используют свои урон и крит.
// У самих атак поддержки ссылки на исходное умение нет.
func (g *damageGroup) triggerGroup() *damageGroup {
	if g.triggerSource != nil {
		return g.triggerSource
	}
	return g
}

// У пассивных серий нет ручного применения, но есть собственные поддержки.
func (p *rotationPlan) supportGroups() []*damageGroup {
	groups := slices.Clone(p.manual)
	for _, g := range p.groups {
		if owner := g.supportOwner(); owner != g {
			groups = append(groups, owner)
		}
	}
	for _, a := range p.fight.chainState.active {
		if !slices.Contains(groups, a.owner) {
			groups = append(groups, a.owner)
		}
	}
	return groups
}

func (f *fight) automaticHit(g *damageGroup, prior, bleedChance, ignited float64) {
	before := f.hazards.electric.count
	if g.triggerSource == nil && (f.gems.burns.exclusive || f.gems.burns.timed) && !g.minion && g.damage.IgniteBase() > 0 {
		f.igniteEvent(g, prior)
	}
	f.runeContact(g)
	frozen := f.frost.hit(g.damage, f.now, f.seconds)
	if frozen {
		f.charges.frozen(f.now)
		f.chargedGround(f.now)
	}
	f.hitWindows(g, prior, frozen)
	if g.triggerSource == nil {
		return
	}
	f.sequenceElectric(g)
	electrocuted := f.hazards.electric.count > before
	if hits := g.damage.ExpectedHits(); hits > 0 {
		f.rewards.onHit(f, g, hits)
	}
	f.observeGemStates(g, prior, electrocuted)
	f.childHits(g, ignited, bleedChance)
}

func (f *fight) sequenceElectric(g *damageGroup) {
	s := g.damage.Stats
	if s["RuneDurationMS"] > 0 || s["ConductiveRuneStrike"] > 0 {
		return
	}
	mult := s["ElectrocuteMultiplier"]
	if mult == 0 {
		mult = g.triggerSource.damage.Stats["ElectrocuteMultiplier"]
	}
	if mult > 0 || f.conductiveTarget() || g.bonus("CanOverload") > 0 {
		f.electricHit(g, g.damage, mult, 1+f.hazards.rareUses+int(g.bonus("ExtraElectrocuteUses")))
	}
}
