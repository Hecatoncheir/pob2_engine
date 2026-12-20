package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func minionBlast(m build.Model, g *damageGroup, skill clientmeta.CreatureSkill, level int) *actorHit {
	n := clientmeta.Summons().Levels[level]
	n = int(configured(m, "minionLevel", float64(n)))
	if m.Groups[g.index-1].MinionLevel > 0 {
		n = m.Groups[g.index-1].MinionLevel
	}
	c := &creature{level: min(100, max(1, n)), more: 1, unique: m.Config["enemyUnique"].Value == "true"}
	g.damage.Stats["MinionLevel"] = float64(c.level)
	return c.newHit(m, g, skill)
}

func (f *fight) placeBone(g *damageGroup) {
	b := &f.gems.shield
	b.owner = g
	b.next = f.now + b.interval
	b.place(g.rite, f.now)
	until := f.now + f.gems.offers.spikeLife
	if until <= f.now {
		b.until = f.now
		g.ready = f.seconds
		return
	}
	if until < b.until {
		b.until = until
		if until <= f.seconds {
			f.gems.add("BoneSpikesLost", 1)
		}
	}
	g.ready = b.until
	f.gems.add("OfferingSkeletonsUsed", 1)
}

func (b *boneShield) explode(t *gemTimeline) {
	g := b.owner
	if g == nil || g.blast == nil || b.distance > g.blast.skill.Stats["active_skill_base_area_of_effect_radius"]/10 {
		return
	}
	g.strikes++
	t.add("BoneShieldExplosions", 1)
	t.add("BoneShieldImpales", g.blast.skill.Stats["inflict_impale_X_times_on_hit"])
}

func (g *damageGroup) boneDamage(s map[string]float64) native.Contribution {
	p := g.blast.contribution(g.strikes, s["RotationSeconds"])
	scale := 1 + g.blast.skill.Stats["active_skill_hit_damage_stun_multiplier_+%_final"]/100
	s["RotationHeavyStunPerSecond"] += p.Hits * 1.5 * scale
	s["BoneShieldExplosionDPS"] += p.Hits
	return p
}
