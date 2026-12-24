package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"math"
)

// Интервалы общие для персонажа. Автосрабатывание не тратит бесплатные чары.
type affinityRotation struct {
	nextSpell, spent        float64
	attacks                 []float64
	spells, cooldowns, used map[string]float64
}

func (f *fight) freeAffinitySpell(g *damageGroup) bool {
	return f.passive.stats["AffinityBonus.FreeSpellInterval"] > 0 && f.now+timeEpsilon >= f.passive.affinity.nextSpell && !g.automatic && !g.minion && clientmeta.IsSpell(g.id) && !clientmeta.HasTag(g.id, "SummonsTotem")
}

func (f *fight) paidAffinity(g *damageGroup, mana float64, free bool) {
	p := &f.passive
	s := p.stats
	if s["AffinitySteps"] == 0 {
		return
	}
	a := &p.affinity
	if free {
		a.nextSpell = f.now + s["AffinityBonus.FreeSpellInterval"]
		s["AffinityFreeCasts"]++
	}
	if threshold := s["Mana"] * s["AffinityBonus.ArcaneSurgeManaSpend"] / 100; threshold > 0 {
		a.spent += mana
		if a.spent+timeEpsilon >= threshold {
			a.spent = math.Mod(a.spent+timeEpsilon, threshold)
			p.surge.add(f.now+8, 1)
			s["AffinitySurges"]++
		}
	}
	if !g.minion && !g.automatic {
		a.record(g, f.now, s)
	}
}

func (a *affinityRotation) record(g *damageGroup, now float64, s map[string]float64) {
	if s["AffinityBonus.SpeedPerAttack"] > 0 && clientmeta.HasTag(g.id, "Attack") {
		a.attacks = append(a.attacks, now+4)
	}
	if s["AffinityBonus.SpeedPerSpell"] > 0 && clientmeta.IsSpell(g.id) {
		if a.spells == nil {
			a.spells = map[string]float64{}
		}
		a.spells[g.id] = now + 8
	}
	if cd := g.damage.Stats["Cooldown"]; cd > 0 && s["AffinityBonus.CooldownPerSkill"]+s["AffinityBonus.DamagePerCooldown"] > 0 {
		if a.used == nil {
			a.used = map[string]float64{}
			a.cooldowns = map[string]float64{}
		}
		a.used[g.id] = now + 8
		a.cooldowns[g.id] = now + a.cooldown(now, cd, s)
	}
}

func affinityActiveAt(entries map[string]float64, now float64) float64 {
	n := 0.
	for _, end := range entries {
		if end > now+timeEpsilon {
			n++
		}
	}
	return n
}

func (a *affinityRotation) cooldown(now, seconds float64, s map[string]float64) float64 {
	return seconds / (1 + affinityActiveAt(a.used, now)*s["AffinityBonus.CooldownPerSkill"]/100)
}

func (p *passiveFight) affinitySpeed(g *damageGroup, now float64) float64 {
	if g.minion || g.automatic {
		return 0
	}
	a := &p.affinity
	if p.stats["AffinityBonus.SpeedPerAttack"] > 0 && clientmeta.HasTag(g.id, "Attack") {
		for len(a.attacks) > 0 && a.attacks[0] <= now+timeEpsilon {
			a.attacks = a.attacks[1:]
		}
		return min(12, p.stats["AffinityBonus.SpeedPerAttack"]*float64(len(a.attacks)))
	}
	if a.spells != nil && clientmeta.IsSpell(g.id) {
		return p.stats["AffinityBonus.SpeedPerSpell"] * affinityActiveAt(a.spells, now)
	}
	return 0
}
