package engine

import "github.com/Hecatoncheir/pob2_engine/internal/build"

func hasIceCry(m build.Model) bool {
	for _, group := range m.Groups {
		if !group.Enabled {
			continue
		}
		for _, gem := range group.Gems {
			if gem.Enabled && gem.ID == "Metadata/Items/Gem/SupportGemVruunsAftermath" {
				return true
			}
		}
	}
	return false
}

func (f *fight) breakCryIce(g *damageGroup) float64 {
	if g.bonus("ExertOnIce") <= 0 {
		return 0
	}
	// Сначала берём осколки, уже существовавшие в момент клича.
	// Возникшие от разрушения этой же стены остаются в очереди.
	n := 0
	if g.bonus("CryFragments") > 0 {
		n = f.shatterFragments()
	}
	if g.bonus("CryCrystals") > 0 {
		n += f.shatterWalls()
	}
	f.gems.add("CryIceDestroyed", float64(n))
	if n < 5 {
		return 0
	}
	extra := g.bonus("ExertOnIce")
	f.gems.add("CryIceBonus", extra)
	return extra
}

func (f *fight) shatterWalls() int {
	var walls []pulseStream
	rest := f.pulses[:0]
	for _, p := range f.pulses {
		if p.crystal == nil {
			rest = append(rest, p)
			continue
		}
		if p.crystal.onlyOne && p.at+timeEpsilon < p.crystal.last {
			continue
		}
		p.expire = false
		p.factor = p.selfFactor
		walls = append(walls, p)
	}
	f.pulses = rest
	count := 0
	for _, p := range walls {
		count += p.count
		f.deliver(p)
	}
	return count
}

func (f *fight) shatterFragments() int {
	var fragments []scheduledAttack
	rest := f.attacks[:0]
	for _, e := range f.attacks {
		if e.iceFragment {
			fragments = append(fragments, e)
		} else {
			rest = append(rest, e)
		}
	}
	f.attacks = rest
	for _, e := range fragments {
		e.at = f.now
		f.resolveAttack(e)
	}
	return len(fragments)
}
