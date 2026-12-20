package engine

import (
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// Один профиль на действие. Броня применяется к одиночному удару,
// до умножения на количество существ и завершённых атак.
type actorHit struct {
	raven                                        *ravenCull
	wolf                                         bool
	hound                                        *houndAura
	coldTotal, bleedBase                         float64
	bleed                                        *native.BleedSeries
	fire, extraFire                              float64
	skill                                        clientmeta.CreatureSkill
	interval, delay, chance, bonus, average, dot float64
	parts                                        native.HitParts
}

func (h *actorHit) contribution(weight, seconds float64) native.Contribution {
	var d native.Contribution
	if seconds <= 0 {
		return d
	}
	d.Parts.AddScaled(h.parts, weight/seconds)
	d.Parts.Add("Fire", h.extraFire/seconds)
	d.Parts.Add("Cold", h.coldTotal/seconds)
	if h.bleed != nil {
		d.Bleed = h.bleed.Mean(seconds)
	}
	d.Hits = d.Parts.Total()
	d.Dot = h.dot * weight / seconds
	return d
}

func (h *actorHit) add(t native.Target, element string, base float64) {
	v := max(0, base) * (1 + h.chance*h.bonus/10000)
	h.average += v
	if element == "Physical" {
		h.bleedBase += v
	}
	if element == "Fire" {
		h.fire += v
	}
	if element == "Physical" {
		v = t.PhysicalHit(v, h.chance, h.bonus)
	} else {
		v *= max(0, 1-t.Resist[element]/100)
	}
	h.parts.Add(element, v)
}

func (c *creature) newHit(m build.Model, g *damageGroup, skill clientmeta.CreatureSkill) *actorHit {
	mods := g.damage.Mods
	h := &actorHit{skill: skill, delay: skill.Stats["base_skill_detonation_time"] / 1000}
	chance := skill.Crit / 100
	if chance == 0 && len(skill.Factors) == 0 {
		chance = 5
	}
	h.chance = min(100, max(0, mods.Resolve("MinionCritChance", nil).Apply(configured(m, "minionCritChance", chance), modifier.Exact)))
	h.bonus = mods.Resolve("MinionCritBonus", nil).Apply(clientmeta.Combat().MonsterCritBonus+clientmeta.Summons().CritBonus+skill.Stats["base_critical_strike_multiplier_+"], modifier.Exact)
	speed, ms := "MinionAttackSpeed", c.profile.AttackMS
	if len(skill.Factors) > 0 {
		speed, ms = "MinionCastSpeed", skill.CastMS
	}
	h.interval = max(.05, ms/1000/max(.01, mods.Resolve(speed, nil).Apply(1, modifier.Exact)), skill.CooldownMS/1000)
	if h.skill.ID == "ApplyTangmazuSwarmAuraPlayer" {
		h.aura(c, g.damage)
		return h
	}
	if len(skill.Factors) > 0 {
		h.spell(c, g.damage)
		return h
	}
	h.attack(m, c, g)
	return h
}

func (h *actorHit) scale(c *creature, d native.SkillDamage, element string, base float64) float64 {
	v := d.Mods.Resolve("MinionDamage", nil)
	v.Increased += c.increase
	if element == "Physical" {
		v.Increased += d.Mods.Resolve("MinionPhysicalDamage", nil).Increased
	}
	return v.Apply(base, modifier.Exact) * c.more
}

func (h *actorHit) aura(c *creature, d native.SkillDamage) {
	for _, element := range []string{"Physical", "Chaos"} {
		v := h.skill.Value(c.level, "base_"+strings.ToLower(element)+"_damage_to_deal_per_minute") / 60
		h.dot += h.scale(c, d, element, v) * max(0, 1-d.Target.Resist[element]/100)
	}
}

func (h *actorHit) spell(c *creature, d native.SkillDamage) {
	for _, element := range damageElements {
		suffix := "_base_" + strings.ToLower(element) + "_damage"
		low := h.skill.Value(c.level, "spell_minimum"+suffix)
		high := h.skill.Value(c.level, "spell_maximum"+suffix)
		if high <= 0 {
			continue
		}
		v := h.scale(c, d, element, (low+high)/2)
		if c.unique {
			v *= 1 + h.skill.Stats["active_skill_damage_+%_final_vs_unique_enemies"]/100
		}
		if c.burning {
			v *= 1 + h.skill.Stats["active_skill_damage_+%_final_vs_burning_enemies"]/100
		}
		h.add(d.Target, element, v)
	}
}

func (h *actorHit) attack(m build.Model, c *creature, g *damageGroup) {
	d := g.damage
	ally := clientmeta.Summons().Damage[c.level-1]
	base := rules.Number("minion_base", ally, c.profile.DamagePct)
	if c.profile.Command.ID == "GreatHuntPackleaderMinion" {
		base = packBase(ally, c.profile.DamagePct)
	}
	hit := h.scale(c, d, "Physical", configured(m, "minionBaseHit", base)*h.skill.Attack/10000)
	converted := 0.
	for _, element := range []string{"Fire", "Cold", "Lightning", "Chaos"} {
		fraction := h.skill.Stats["active_skill_base_physical_damage_%_to_convert_to_"+strings.ToLower(element)] / 100
		converted += fraction
		h.add(d.Target, element, hit*fraction)
	}
	h.add(d.Target, "Physical", hit*(1-converted))
	gain := d.Mods.Resolve("MinionPhysicalAsChaos", nil).Base
	if clientmeta.HasTag(g.id, "CreatesCompanion") || clientmeta.HasTag(g.id, "Companion") {
		gain += d.Mods.Resolve("CompanionGainChaos", nil).Base
	}
	h.add(d.Target, "Chaos", hit*gain/100)
	extra := c.life * h.skill.Stats["arsonist_destructive_link_%_of_life_as_fire_damage"] / 100
	if extra > 0 {
		h.add(d.Target, "Fire", h.scale(c, d, "Fire", extra))
	}
}

func (f *fight) actorStrike(g *damageGroup, n float64) {
	if f.dead || n <= 0 || g.actor.parts.Total() <= 0 {
		return
	}
	f.actorExposure(g, n)
	if g.actor.raven != nil {
		g.actor.raven.strike(f)
	}
	if g.actor.wolf {
		f.wolfStrike(g, n)
	}
	if g.id == ragingSpiritsID {
		f.spiritIgnition(g, n)
	}
	f.agony.hit(f.now, g.actor.parts.Total()*n)
	g.strikes += n
	g.weight += n * f.gems.predator.factor(f.now)
	f.record(g, "hit", n, 0)
}

func (f *fight) actorAttack(g *damageGroup, at, n float64) {
	if g == nil || n <= 0 {
		return
	}
	at += g.actor.delay
	if at > f.seconds+timeEpsilon {
		return
	}
	if at <= f.now+timeEpsilon {
		f.actorStrike(g, n)
		return
	}
	f.queueAttack(scheduledAttack{at: at, hit: g, factor: n})
}
