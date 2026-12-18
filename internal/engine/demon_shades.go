package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type darkInfusion struct{ until, pct float64 }

func (g *damageGroup) defensivePreparation() bool {
	return g.sequence != nil && (g.sequence.kind == "counter" || g.sequence.kind == "nightmare" || g.sequence.kind == "prey")
}

func (a *actionSeries) nightmareTiming() {
	s := a.owner.damage.Stats
	rate := s["WeaponSpeed"]
	if s["OffHandSpeed"] > 0 {
		rate *= 1 + a.child("active_skill_attack_speed_+%_final_while_dual_wielding")/100
	}
	a.reaction.interval = max(.05, 1/max(.01, rate))
}

func (v *darknessState) infuse(now, amount float64) {
	a := v.nightmare
	if a == nil || now >= a.expires {
		return
	}
	end := now + a.root("demon_shade_infusion_duration_ms")/1000
	bonus := amount * a.root("demon_shade_buff_damage_+%_per_darkness_consumed")
	v.infusions = append(v.infusions, darkInfusion{end, bonus})
}

func (f *fight) shadeCreated() {
	a := f.gems.night.nightmare
	if a != nil && f.now >= a.expires {
		a.gainGlory(a.root("gain_X_glory_when_a_shade_is_created"))
	}
}

func (f *fight) mirrorShade(a *actionSeries) {
	v := &f.gems.night
	if v.nightmare == nil {
		return
	}
	f.shadeCreated()
	duration := a.duration
	if a.death > 0 {
		duration = min(duration, a.death)
	}
	v.illusions = append(v.illusions, f.now+duration)
}

func (a *actionSeries) transformShades(f *fight) {
	v := &f.gems.night
	n := 1 + a.reaction.initialShades
	a.reaction.initialShades = 0
	for _, b := range v.shades {
		for _, end := range b.expiry {
			if end > f.now {
				n++
			}
		}
		b.expiry = nil
	}
	for _, end := range v.illusions {
		if end > f.now {
			n++
		}
	}
	v.illusions = nil
	v.infusions = nil
	limit := max(0, 3+a.owner.damage.Mods.Resolve("ShadeLimit", nil).Base)
	a.reaction.shades = min(limit, n)
	f.gems.add("ShadesTransformed", a.reaction.shades)
}

func (a *actionSeries) nightmareStrike(f *fight) {
	if len(a.hits) < 2 {
		return
	}
	v := &f.gems.night
	v.infusions = slices.DeleteFunc(v.infusions, func(b darkInfusion) bool { return b.until <= f.now+timeEpsilon })
	bonus := 0.
	for _, b := range v.infusions {
		bonus += b.pct
	}
	h := a.hits[1]
	original := h.damage
	if bonus > 0 {
		base := a.owner.damage
		base.Mods = slices.Clone(base.Mods)
		base.Mods.Add("Damage", modifier.Increase, bonus, "nightmare.darkness")
		h.damage = partDamage(base, a.Linked[0], a.level)
		h.damage.Stats["SequencePart"] = 1
		for i, typ := range damageElements {
			key := typ + "Average"
			h.support.procs.extra[i] += (h.damage.Stats[key] - original.Stats[key]) * a.reaction.shades
		}
		f.gems.add("InfusedShadeStrikes", a.reaction.shades)
	}
	for range int(a.reaction.shades) {
		a.react(f, 1, f.now, 1)
	}
	h.damage = original
}

func (a *actionSeries) prepareCounter(m build.Model) {
	h := &a.reaction.counter
	h.projectile = m.Config["guardProjectile"].Value == "true"
	h.stunPeriod = configured(m, "guardStunSeconds", 0)
	h.distance = configured(m, "enemyDistance", 0)
	key := "base_maximum_active_block_distance_for_non_projectiles"
	if h.projectile {
		key = "base_maximum_active_block_distance_for_projectiles"
	}
	h.rangeM = a.root(key) / 10
}
func (a *actionSeries) intercept(f *fight) bool {
	v := a.reaction
	h := &v.counter
	if h.distance > h.rangeM {
		return false
	}
	v.armed = false
	if v.stunned || a.counterStun(f) {
		return false
	}
	if len(a.Linked) == 0 || len(a.Linked[0].Parts) == 0 {
		return true
	}
	f.gems.night.stealth = true
	f.shadeCreated()
	f.engulfTarget(nil, gemRite{id: a.Linked[0].ID, part: a.Linked[0].Parts[0], level: a.level})
	f.gems.night.engulf.counter = a
	f.gems.add("DuplicityDodges", 1)
	a.react(f, 0, f.now, 1)
	return true
}
func (a *actionSeries) counterStun(f *fight) bool {
	if f.defence == nil {
		return false
	}
	h := &a.reaction.counter
	s := f.defence.stats
	base := s["StunThreshold"] * (1 + a.root("stun_threshold_+%_final_while_performing_action")/100)
	h.threshold = math.Max(0, a.owner.damage.Mods.Resolve("HeavyStunThresholdAction", nil).Apply(base, modifier.Exact))
	s["GuardStunThreshold"] = h.threshold
	return h.heavyStun(s, f.now)
}
