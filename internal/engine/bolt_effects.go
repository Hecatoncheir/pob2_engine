package engine

import (
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type boltEffects struct {
	trackShock, frozen, immobilised, electric, heated bool
	shock                                             remainder
	shockUntil, heat, generated, spent                float64
	armed                                             []stormBolt
	detonated, chained, riven, rivenHits              float64
}
type stormBolt struct {
	owner                  *boltShot
	ready, expires, factor float64
}

func (p *rotationPlan) prepareBoltEffects(m build.Model) {
	v := &p.fight.bolts
	v.heat = configured(m, "initialHeat", 0)
	v.heated = m.Config["consumedHeat"].Value == "true"
	v.frozen = m.Config["enemyFrozen"].Value == "true"
	v.electric = m.Config["enemyElectrocuted"].Value == "true"
	v.immobilised = v.frozen || v.electric || m.Config["enemyImmobilised"].Value == "true" || m.Config["enemyHeavyStunned"].Value == "true" || m.Config["enemyPinned"].Value == "true"
	for _, g := range p.manual {
		p.passiveMagazine(g)
		if g.shot != nil && g.shot.id == "ShockburstShardsPlayer" {
			v.trackShock = true
		}
	}
}

func (v *boltEffects) observeShock(d native.SkillDamage, now float64) {
	if !v.trackShock || d.ShockBase() <= 0 {
		return
	}
	chance, duration := d.ShockWindow()
	if v.shock.take(chance) > 0 {
		v.shockUntil = max(v.shockUntil, now+duration)
	}
}

func (v *boltEffects) report(s map[string]float64) {
	if v.generated > 0 || v.spent > 0 {
		s["HeatGenerated"] = v.generated
		s["HeatSpent"] = v.spent
		s["HeatRemaining"] = v.heat
	}
	if v.detonated+v.chained > 0 || len(v.armed) > 0 {
		s["StormboltsDetonated"] = v.detonated
		s["StormboltsChained"] = v.chained
		s["StormboltsPending"] = float64(len(v.armed))
	}
	if v.rivenHits > 0 {
		s["RivenArmourHits"] = v.rivenHits
	}
}

func (v *boltEffects) spendHeat(cost float64) bool {
	if cost <= 0 || !v.heated && v.heat < cost {
		return false
	}
	v.heat = max(0, v.heat-cost)
	v.spent += cost
	return true
}

func (f *fight) fireBolt(g *damageGroup, factor float64) {
	b, v, s := g.shot, &f.bolts, g.damage.Stats
	factor *= max(1, s["MergedFragments"])
	switch b.id {
	case "GlacialBoltPlayer":
		f.strikeOnce(g, factor)
		if g.crystals != nil && b.secondary != nil {
			f.placeCrystals(g, factor)
		}
		return
	case "HailstormRoundsPlayer":
		f.hail(g, factor)
		return
	case "RapidShotPlayer":
		v.heat = min(s["HeatLimit"], v.heat+1)
		v.generated++
	case "IncendiaryShotPlayer":
		if v.spendHeat(s["IncendiaryHeatCost"]) {
			b.heated++
		}
	case "FragmentationRoundsPlayer":
		f.fragment(g, factor)
		return
	case "ShockburstShardsPlayer":
		f.shockburst(g, factor)
		return
	case "HighVelocityRoundsPlayer":
		if f.rivenShot(g, factor) {
			return
		}
	case "GalvanicRoundsPlayer":
		f.strikeOnce(g, factor)
		if b.landed.take(g.damage.ExpectedHits()) > 0 {
			f.triggerStorm(int(s["BoltChains"]), false)
		}
		return
	case "SiegeCascadePlayer", "IceShardsPlayer", "StormblastBoltsPlayer", "PlasmaBlastPlayer":
		f.fireAreaBolt(g, factor)
		return
	}
	f.strikeOnce(g, factor)
}

func (f *fight) fragment(g *damageGroup, factor float64) {
	b := g.shot
	shatter := (f.bolts.frozen || f.frost.until > f.now) && b.landed.take(g.damage.ExpectedHits()) > 0
	if shatter {
		f.scavengeShards()
		f.consumeFreeze()
	}
	f.strikeOnce(g, factor)
	if shatter {
		f.boltExtra(b, factor/max(1, g.damage.Stats["MergedFragments"]))
	}
}

func (f *fight) boltExtra(b *boltShot, factor float64) {
	b.secondary.casts++
	f.extraStrike(b.secondary.hit, factor)
}

func (f *fight) fireAreaBolt(g *damageGroup, factor float64) {
	b, s := g.shot, g.damage.Stats
	switch b.id {
	case "SiegeCascadePlayer":
		f.queueAttack(scheduledAttack{hit: g, at: f.now + b.delay, factor: factor, siege: true})
		b.secondary.casts++
		f.queueAttack(scheduledAttack{hit: b.secondary.hit, at: f.now + b.delay + s["SiegeExplosionDelay"], factor: factor, siege: true})
	case "IceShardsPlayer":
		f.strikeOnce(g, factor)
		f.placeIceShard(g, factor)
	case "StormblastBoltsPlayer":
		f.queueAttack(scheduledAttack{hit: g, at: f.now + b.delay, factor: factor})
		f.placeStormBolts(g, factor)
	case "PlasmaBlastPlayer":
		f.strikeOnce(g, factor)
		if b.secondary != nil {
			f.boltExtra(b, factor)
		}
	}
}

func (f *fight) siegeFactor(g *damageGroup) float64 {
	if f.bolts.immobilised || f.frost.until > f.now || f.hazards.electric.expires > f.now {
		return 1 + g.damage.Stats["SiegeBonusPct"]/100
	}
	return 1
}

func (f *fight) placeIceShard(g *damageGroup, factor float64) {
	b := g.shot
	v := b.part.Stats
	wait := g.damage.Stats["IceShardWait"]
	delay := v["permafrost_shard_arming_time_ms"]/1000 + wait
	life := g.damage.Mods.Resolve("SkillDuration", nil).Apply(v["base_skill_effect_duration"]/1000, modifier.Exact)
	for len(b.shards) > 0 && b.shards[0] <= f.now+timeEpsilon {
		b.shards = b.shards[1:]
	}
	if len(b.shards) >= int(v["permafrost_shard_limit"]) {
		b.skipped++
		return
	}
	b.shards = append(b.shards, f.now+min(delay, life))
	if delay >= life {
		b.skipped++
		return
	}
	if wait >= v["permafrost_shard_bonus_damage_delay_ms"]/1000 {
		factor *= 1 + v["permafrost_shard_damage_+%_final_after_1_second"]/100
	}
	b.secondary.casts++
	f.queueAttack(scheduledAttack{hit: b.secondary.hit, at: f.now + delay, factor: factor})
}

func (f *fight) placeStormBolts(g *damageGroup, factor float64) {
	b := g.shot
	a, _ := clientmeta.Ammo(g.id)
	v := a.Shot.Parts[0].Stats
	life := g.damage.Mods.Resolve("SkillDuration", nil).Apply(v["base_skill_effect_duration"]/1000, modifier.Exact)
	limit := int(v["stormblast_bolts_maximum_active_bolt_count"])
	if limit < 1 || life <= 0 {
		return
	}
	for range b.projectiles {
		if len(f.bolts.armed) >= limit {
			f.bolts.armed[0].owner.skipped++
			f.bolts.armed = f.bolts.armed[1:]
		}
		at := f.now + b.delay
		f.bolts.armed = append(f.bolts.armed, stormBolt{b, at, at + life, factor})
	}
}

// Болт расходуется только один раз. Цепной разряд не получает усиление детонатора.
func (f *fight) triggerStorm(chains int, detonator bool) {
	v := &f.bolts
	left := v.armed[:0]
	for _, e := range v.armed {
		switch {
		case e.expires <= f.now:
			e.owner.skipped++
			continue
		case e.ready > f.now || (!detonator && chains <= 0):
			left = append(left, e)
			continue
		case detonator:
			v.detonated++
			e.factor *= 1 + e.owner.part.Stats["active_skill_damage_+%_final_if_detonated_by_detonator"]/100
		default:
			chains--
			v.chained++
		}
		f.boltExtra(e.owner, e.factor)
	}
	v.armed = left
}

// Сначала выбирается урон попадания по разрушенной броне, затем
// сохраняется доля физического урона до снижения защитой.
func (f *fight) rivenShot(g *damageGroup, factor float64) bool {
	a := f.armour
	if a == nil {
		return false
	}
	a.advance(f.now)
	if !a.broken {
		return false
	}
	b := g.shot
	f.boltExtra(b, factor)
	if b.landed.take(g.damage.ExpectedHits()) > 0 {
		hit := b.secondary.hit.damage.Stats["PhysicalAverage"] * factor
		f.bolts.riven = hit * b.part.Stats["exploit_debuff_attack_damage_to_convert_to_magnitude_%"] / 100
		a.until = f.now + g.armour.duration
	}
	return true
}

func (f *fight) applyRiven(g *damageGroup) {
	v := &f.bolts
	if v.riven <= 0 || f.armour == nil || !f.armour.broken || (!g.grantedAttack && !clientmeta.HasTag(g.id, "Attack")) {
		return
	}
	g.damage.Stats = maps.Clone(g.damage.Stats)
	g.damage.AddFixedPhysical(v.riven)
	g.rivenBonus += v.riven
	v.rivenHits += g.damage.ExpectedHits()
}

func (g *damageGroup) heatedIgnite(d native.SkillDamage) native.SkillDamage {
	if g.shot == nil || g.shot.heated <= 0 || g.strikes <= 0 {
		return d
	}
	pct := d.Stats["HeatedIgnitePct"] * math.Min(1, g.shot.heated/g.strikes)
	d.Mods = slices.Clone(d.Mods)
	d.Mods.Add("IgniteMagnitude", modifier.More, pct, g.id)
	return d
}

func (f *fight) shockburst(g *damageGroup, factor float64) {
	b, v := g.shot, &f.bolts
	active := g.damage.Target.Shocked || v.electric || v.shockUntil > f.now || f.hazards.electric.expires > f.now
	f.strikeOnce(g, factor)
	if active && b.landed.take(g.damage.ExpectedHits()) > 0 {
		f.boltExtra(b, factor/max(1, g.damage.Stats["MergedFragments"]))
	}
}
