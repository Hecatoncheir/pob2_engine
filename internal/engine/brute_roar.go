package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type bruteRoar struct {
	skill                     clientmeta.CreatureSkill
	damage, rangeMetres, cold float64
	frozen                    bool
	window                    buffWindow
}

func (f *fight) prepareRoar(m build.Model, groups []*damageGroup) {
	if m.Config["bruteWarcry"].Value != "true" {
		return
	}
	for _, g := range groups {
		if g.id != clientmeta.BruteGem || g.rate <= 0 {
			continue
		}
		level := int(g.damage.Stats["MinionGemLevel"])
		command := clientmeta.Actions(g.id)[0].Linked[0].Timing(level)
		profile := clientmeta.UndeadFor(g.id).Command
		rule := clientmeta.Special{Kind: "roar", CastMS: command.Cast * 1000, CooldownMS: profile.CooldownMS, Mana: map[int]float64{level: command.Cost["Mana"]}}
		a := &specialAttack{group: g, rule: rule}
		if command.Cast <= 0 || !a.commandCost() {
			continue
		}
		f.specials = append(f.specials, a)
		g.roar = &bruteRoar{skill: profile, damage: g.roarDamage(m, profile), rangeMetres: configured(m, "enemyDistance", 0), frozen: m.Config["enemyFrozen"].Value == "true"}
	}
}

func (g *damageGroup) roarDamage(m build.Model, skill clientmeta.CreatureSkill) float64 {
	level := int(g.damage.Stats["MinionLevel"])
	base := (skill.Value(level, "secondary_minimum_base_cold_damage") + skill.Value(level, "secondary_maximum_base_cold_damage")) / 2
	c := &creature{level: level, more: 1}
	h := c.newHit(m, g, skill)
	base = h.scale(c, g.damage, "Cold", base)
	h.add(g.damage.Target, "Cold", g.damage.Mods.Resolve("CommandDamage", nil).Apply(base, modifier.Exact))
	return h.parts.Total()
}

func (g *damageGroup) aliveMinions(at, otherwise float64) float64 {
	if g.pack == nil {
		return otherwise
	}
	n := 0.
	for _, w := range g.pack.windows {
		if w.from <= at && at < w.to {
			n++
		}
	}
	return n
}

func (b *bruteRoar) issue(f *fight, a *specialAttack) {
	s := f.gems.stats
	s["BruteCommandMana"] += a.cost
	s["MinionCommandMana"] += a.cost
	if b.rangeMetres > b.skill.Stats["active_skill_base_area_of_effect_radius"]/10 || a.group.aliveMinions(f.now, 1) == 0 {
		return
	}
	s["BruteRoars"]++
	b.window.start(f.now, f.seconds, b.skill.Stats["base_skill_effect_duration"], 10)
	s["BruteIntimidateEnd"] = max(s["BruteIntimidateEnd"], b.window.end)
	s["BruteIntimidateSeconds"] = max(s["BruteIntimidateSeconds"], b.window.uptime)
	if f.gems.ice.consume(f.now) {
		s["BruteAllyFreezesConsumed"]++
		b.cold += b.damage
	}
	if b.frozen {
		s["BruteFreezesConsumed"]++
		b.cold += b.damage
	}
}

func (b *bruteRoar) apply(s map[string]float64, p *native.Contribution) {
	seconds := s["RotationSeconds"]
	if seconds <= 0 {
		return
	}
	cold := b.cold / seconds
	p.Hits += cold
	p.Parts.Add("Cold", cold)
	s["BruteRoarColdDPS"] += cold
	p.Taken += max(0, b.window.value*b.window.uptime/seconds-s["DeclarationMeanPct"])
}

func intimidateReduction(s map[string]float64, at float64) float64 {
	pct := 0.
	if at < s["AlignedIntimidateEnd"] {
		pct = s["AlignedIntimidatePct"]
	}
	if at < s["BruteIntimidateEnd"] {
		pct = max(pct, 10)
	}
	return pct
}
