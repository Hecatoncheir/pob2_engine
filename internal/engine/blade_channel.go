package engine

import (
	"fmt"
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const plungeGem = "Metadata/Items/Gems/SkillGemBladePlunge"

type bladeChannel struct {
	source                                    *bladeSource
	blood, sand, primed, coated               bool
	attack, hold, release, more, diskInterval float64
	contact                                   int
	charged                                   *damageGroup
}

func (q sequence) plungePeriod(r *calculation.Result, period float64, t clientmeta.ActionTime) float64 {
	s := r.Stats
	s["AttackSeconds"] = 1 / s["WeaponSpeed"]
	s["ChannelBaseManaPerMinute"] = t.Cost["ManaPerMinute"]
	s["PlungeAttackSeconds"] = period
	s["ChannelMinSeconds"] = period
	maximum := q.root("base_maximum_channel_time_ms") / 1000
	s["ChannelHeldSeconds"] = min(maximum, max(period, s["ChannelHeldSeconds"]))
	s["ChannelEndSeconds"] = period * q.root("channel_end_duration_as_%_of_use_time") / 100
	return 1 / finishChannelCost(r, 1/period)
}

func (a *actionSeries) preparePlunge(m build.Model, r *calculation.Result) {
	g := a.owner
	v := newBladeSource(m, r, g, a.Linked[0], a.level)
	v.count = min(v.limit, int(a.root("base_number_of_fissures")))
	g.pillar = v
	s := g.damage.Stats
	b := &bladeChannel{source: v, attack: s["PlungeAttackSeconds"], hold: s["ChannelHeldSeconds"], release: s["ChannelEndSeconds"],
		coated: m.Config["coatedInBlood"].Value == "true", blood: m.Config["onBloodStance"].Value == "true", sand: m.Config["onSandStance"].Value == "true"}
	if b.blood && b.sand {
		missing(r, "onBloodStance", "Для «Прокола земли» выберите одну стойку. Рассчитаны клинки без стойки.")
		b.blood, b.sand = false, false
	}
	a.plunge = b
	a.addHits(a.Root)
	b.primed = b.hold+timeEpsilon >= 2*b.attack
	b.contact = min(v.limit, int(configured(m, "bladeOverlaps", 1)))
	v.contact = min(v.count, b.contact)
	b.diskInterval = a.Root.Parts[4].Value(a.level, "sand_disk_hit_frequency_ms") / 1000
	a.plungeParts(r)
	assumption(r, "plunge", "Удар и появление клинков завершают первую атаку. После ещё одной атаки клинки подготовлены. По умолчанию цель задевает один клинок. Области крови не складываются.")
}

func (a *actionSeries) plungeParts(r *calculation.Result) {
	b := a.plunge
	root := a.Root.Parts
	explosion := root[1]
	b.more = 1
	if b.primed {
		b.more += explosion.Value(a.level, "plunging_blade_damage_+%_final_at_max_charge") / 100
	}
	area := areaScale(a.owner.damage.Mods, 0, 0)
	radius := explosion.Value(a.level, areaRadius)
	if b.primed {
		radius += explosion.Value(a.level, "plunging_blade_explosion_base_radius_+_at_max_charge")
	}
	a.hits[1].damage.Stats["ChainHitRadius"] = radius * area
	a.hits[0].damage.Stats["ChainHitRadius"] = root[0].Value(a.level, areaRadius) * area
	a.hits[4].damage.Stats["ChainHitRadius"] = root[4].Value(a.level, areaRadius) * area
	explosion.Stats = maps.Clone(explosion.Stats)
	explosion.Stats["active_skill_base_physical_damage_%_to_convert_to_lightning"] = explosion.Stats["plunging_blade_physical_damage_%_to_convert_to_lightning_when_blade_is_charged"]
	effect := a.Root
	effect.Parts = []clientmeta.Part{explosion}
	a.addHits(effect)
	b.charged = a.hits[len(a.hits)-1]
	b.charged.id = "ChargedBladePlunge"
	b.charged.damage.Stats["ChainHitRadius"] = radius * area
	dot := root[3].Value(a.level, "base_physical_damage_to_deal_per_minute") / 60
	dot = a.owner.damage.Mods.Resolve("Damage", modifier.Scope{"physical": true, "area": true, "dot": true}).Apply(dot, modifier.Exact)
	a.hits[3].actor = &actorHit{dot: dot * max(0, 1-a.owner.damage.Target.Resist["Physical"]/100)}
	key := fmt.Sprintf("Group%dPlunge", a.owner.index)
	r.Stats[key+"Fissures"] = float64(b.source.count)
	r.Stats[key+"ImpactRadius"] = a.child(areaRadius) * area / 10
	r.Stats[key+"ExplosionRadius"] = radius * area / 10
	r.Stats[key+"ExplosionFactor"] = b.more
}

func (a *actionSeries) channelBlades(f *fight, cast float64) {
	b := a.plunge
	end := f.now + cast
	scale := cast / (b.hold + b.release)
	impact := f.now + b.attack*scale
	release := f.now + b.hold*scale
	f.until(min(impact, f.seconds))
	if f.dead || impact > f.seconds+timeEpsilon {
		return
	}
	a.owner.uses++
	f.fromCast(a.owner)
	f.completedSupports(a.owner)
	a.attack(f, 0, f.now, 1)
	a.plantBlades(f)
	a.stanceArea(f, release)
	f.until(min(release, f.seconds))
	if f.dead || release > f.seconds+timeEpsilon {
		return
	}
	a.explodeBlades(f)
	f.until(min(end, f.seconds))
}

func (a *actionSeries) plantBlades(f *fight) {
	v := a.plunge.source
	cold := f.bladeCharge(a.owner)
	v.impact.bladeCold = cold
	if a.impactOffset <= a.child(areaRadius)*areaScale(a.owner.damage.Mods, 0, 0)+timeEpsilon {
		for range v.contact {
			f.extraStrike(v.impact, 1)
		}
	}
	for range v.count {
		f.gems.pillars.plant(v, f.now, cold)
	}
	f.gems.add("BuriedBladesCreated", float64(v.count))
}

func (a *actionSeries) stanceArea(f *fight, release float64) {
	b := a.plunge
	if b.source.contact == 0 {
		return
	}
	duration := min(release, f.seconds) - f.now
	if b.blood && a.impactOffset <= a.Root.Parts[3].Value(a.level, areaRadius)*areaScale(a.owner.damage.Mods, 0, 0) {
		a.hits[3].weight += duration
		f.gems.add("PlungeBloodSeconds", duration)
	}
	if b.sand && b.diskInterval > 0 {
		count := int(math.Floor((duration + timeEpsilon) / b.diskInterval))
		for i := 1; i <= count; i++ {
			for range b.source.contact {
				a.attack(f, 4, f.now+float64(i)*b.diskInterval, 1)
			}
		}
	}
}

func (v activeBlade) chargedAt(at float64) bool {
	return at+timeEpsilon >= v.end-v.source.duration+v.source.delay && at <= v.until+timeEpsilon
}

func (a *actionSeries) explodeBlades(f *fight) {
	b := a.plunge
	field := &f.gems.pillars
	left := b.contact
	coated := b.coated || f.rewards.consumeBlood(false)
	for _, v := range field.active {
		if v.end <= f.now {
			continue
		}
		f.gems.add("PlungeBladesExploded", 1)
		charged := v.chargedAt(f.now)
		if charged {
			f.gems.add("PlungeRays", a.Root.Parts[2].Value(a.level, "blade_pillar_number_of_beams_to_create"))
		}
		if left <= 0 {
			continue
		}
		left--
		hit := a.hits[1]
		if charged {
			hit = b.charged
			a.attack(f, 2, f.now, 1)
		}
		hit.bladeCold = v.cold
		a.plungeBlast(f, hit, coated)
	}
	field.active = nil
}

func (a *actionSeries) plungeBlast(f *fight, hit *damageGroup, coated bool) {
	if a.impactOffset > hit.damage.Stats["ChainHitRadius"]+timeEpsilon {
		f.gems.add("ChainHitsOutsideArea", 1)
		return
	}
	chance := 0.
	if coated && a.Root.Parts[1].Has("plunging_blade_explosion_inflict_bleeding_on_hit_when_coated_in_blood") {
		if hit.sacrament == nil {
			hit.sacrament = &native.BleedSeries{}
		}
		chance = 100
		f.gems.add("PlungeBloodHits", 1)
	}
	before := f.charges.primed
	f.charges.primed = false
	f.resolveStrike(hit, a.plunge.more, chance, 0)
	f.charges.primed = before
}
