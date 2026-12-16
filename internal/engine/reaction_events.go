package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"math"
	"slices"
)

func (a *actionSeries) beginReaction(f *fight) {
	v := a.reaction
	if a.required > 0 {
		a.used += a.required
		a.glory = max(0, a.glory-a.required)
		a.owner.ready = max(a.expires, a.owner.ready)
	}
	switch a.kind {
	case "pounce":
		a.react(f, 0, f.now, 1)
	case "arrows":
		v.remaining = a.root("shearing_bolts_number_of_empowered_attacks")
	case "mark", "prey":
		a.owner.ready = max(a.expires, a.owner.ready)
		if a.delay > 0 && a.delay <= a.duration {
			a.react(f, 0, f.now+a.delay, 1)
		}
	case "counter":
		v.armed = true
	case "weaver":
		a.throwSocketed(f)
	default:
		a.periodicReaction(f)
	}
}

func (a *actionSeries) periodicReaction(f *fight) {
	v := a.reaction
	switch a.kind {
	case "stars":
		extra := max(0, 1+v.nearby-a.root("walking_calamity_ignore_first_x_enemies_for_frequency_increase"))
		rate := min(a.root("walking_calamity_meteor_frequency_+%_cap"), extra*a.root("walking_calamity_meteor_frequency_+%_per_enemy_in_walking_calamity_radius"))
		v.interval = a.root("walking_calamity_spawn_meteor_every_ms") / 1000 / (1 + rate/100)
		a.owner.ready = f.seconds
		a.expires = f.seconds
	case "apocalypse":
		v.interval = a.root("unleash_the_elements_base_trigger_frequency_ms") / 1000
	case "nightmare":
		a.react(f, 0, f.now, 1)
	}
	if v.interval > 0 {
		a.period = max(.02, v.interval)
		a.next = f.now + a.period
	}
}

func (a *actionSeries) tickReaction(f *fight) {
	if a.kind == "powder" {
		if a.cooldown != nil && a.available(f.now) {
			a.stock.take(f.now, a.cooldown)
			a.react(f, 0, f.now, 1)
		}
		return
	}
	if f.now > a.expires+timeEpsilon {
		a.next = 0
		return
	}
	switch a.kind {
	case "stars":
		a.fallingStar(f)
	case "apocalypse":
		a.elementalStorm(f)
	case "nightmare":
		a.react(f, 1, f.now, a.reaction.shades)
	case "ancestral":
		a.react(f, 0, f.now, 1)
	default:
		a.spawnObjects(f, 1)
	}
}

func (a *actionSeries) fallingStar(f *fight) {
	v := a.reaction
	v.objects++
	every := a.root("walking_calamity_large_meteor_every")
	if every > 0 && math.Mod(v.objects, every) == 0 && v.ready <= f.now {
		a.react(f, 1, f.now, 1)
		v.ready = f.now + a.root("walking_calamity_large_meteor_same_target_prevention_duration_ms")/1000
		return
	}
	a.react(f, 0, f.now, 1)
}

func (a *actionSeries) elementalStorm(f *fight) {
	v := a.reaction
	index := int(v.objects) % 3
	v.objects++
	if len(a.Linked) < 3 {
		return
	}
	x := a.Linked[index]
	switch index {
	case 0:
		n := min(a.overlap, a.value(x, "unleash_blizzard_number_of_bolts"))
		dt := a.value(x, "unleash_blizzard_minimum_bolt_frequency_ms") / 1000
		for i := 0.; i < n; i++ {
			a.react(f, 0, f.now+dt*i, 1)
		}
	case 1:
		a.react(f, 1, f.now+a.value(x, "unleash_meteor_time_till_impact_ms")/1000, 1)
	case 2:
		dt := a.value(x, "unleash_static_field_time_till_final_strike_ms") / 1000
		n := a.value(x, "unleash_static_field_number_of_pluses")
		for i := 0.; i < n; i++ {
			a.react(f, 2, f.now+dt*i/n, 1)
		}
		a.react(f, 3, f.now+dt, 1)
	}
}

func (f *fight) counterHit() bool {
	for _, a := range f.chainState.active {
		if a.kind != "counter" || !a.reaction.armed {
			continue
		}
		a.reaction.armed = false
		if a.reaction.stunned {
			return false
		}
		a.react(f, 0, f.now, 1)
		a.react(f, 1, f.now, 1)
		return true
	}
	return false
}

func (f *fight) reactToUse(g *damageGroup) {
	if g.automatic || g.minion {
		return
	}
	cry := g.charge.Kind == "warcry" || clientmeta.HasTag(g.id, "Warcry")
	for _, a := range f.chainState.active {
		if a.reaction == nil || a.owner == g {
			continue
		}
		a.onOtherUse(f, g, cry)
	}
}

func (a *actionSeries) onOtherUse(f *fight, g *damageGroup, cry bool) {
	switch a.kind {
	case "solerai", "ngamahu":
		a.spirit(f, g)
	case "stoneBurst":
		if cry {
			a.shatterStones(f)
		}
	}
}

func (a *actionSeries) spirit(f *fight, g *damageGroup) {
	if !clientmeta.HasTag(g.id, "Spell") || !clientmeta.HasTag(g.id, "Fire") || g.damage.Stats["ChainGranted"] > 0 {
		return
	}
	v := a.reaction
	if a.kind == "ngamahu" && (!v.boosted || g.damage.ExpectedHits() <= 0) {
		return
	}
	v.spirits = slices.DeleteFunc(v.spirits, func(end float64) bool { return end <= f.now })
	limit := a.root("base_number_of_spirits_of_solerai_allowed")
	if limit > 0 && float64(len(v.spirits)) >= limit {
		return
	}
	end := min(f.seconds, f.now+a.duration)
	v.spirits = append(v.spirits, end)
	period := a.Linked[0].Timing(a.level).Cast
	for t := f.now + period; period > 0 && t <= end+timeEpsilon; t += period {
		a.react(f, 0, t, 1)
	}
}

func (a *actionSeries) onRelatedHit(f *fight, g *damageGroup) {
	v := a.reaction
	if g.automatic || f.now >= a.expires || f.now < v.ready {
		return
	}
	switch a.kind {
	case "arrows":
		if v.remaining <= 0 || !clientmeta.HasTag(g.id, "Projectile") || !clientmeta.HasTag(g.id, "Attack") {
			return
		}
		v.remaining--
		n := min(a.overlap, a.child("base_number_of_projectiles"))
		a.react(f, 0, f.now+a.delay, n*min(1, g.damage.ExpectedHits()))
		v.ready = f.now + float64(a.Linked[0].Cooldown[a.level][1])/1000
	case "ancestral":
		if len(a.Linked) < 2 || !clientmeta.HasTag(g.id, "Melee") {
			return
		}
		a.react(f, 1, f.now, min(1, g.damage.ExpectedHits()))
		v.ready = f.now + float64(a.Linked[1].Cooldown[a.level][1])/1000
	}
}
