package engine

import (
	"maps"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type chainBuff struct {
	committed                                       float64
	gated                                           bool
	charge                                          int
	stacks, glory, required, earned, perShock, used float64
	flat, remaining, empowered, guard, guardSeconds float64
	element                                         int
	last                                            *damageGroup
	lastUse                                         float64
}

func (q sequence) shield(r *calculation.Result, w equipment, source string) bool {
	if w.unverified || !strings.Contains(w.definition.ID, "/Shields/") {
		warn(r, source, "Для волны клича нужен щит во второй руке.")
		return false
	}
	steps := math.Floor(w.mods.Resolve("Armour", nil).Base / 15)
	s := r.Stats
	s["WaveMin"] = q.child("off_hand_weapon_minimum_physical_damage") + steps*q.child("off_hand_minimum_added_physical_damage_per_15_shield_armour")
	s["WaveMax"] = q.child("off_hand_weapon_maximum_physical_damage") + steps*q.child("off_hand_maximum_added_physical_damage_per_15_shield_armour")
	return true
}

func (a *actionSeries) shieldBase(d native.SkillDamage) native.SkillDamage {
	d.Stats = maps.Clone(d.Stats)
	d.Stats["WeaponPhysicalMin"], d.Stats["WeaponPhysicalMax"] = d.Stats["WaveMin"], d.Stats["WaveMax"]
	return d
}

func (a *actionSeries) prepareBuff(m build.Model) {
	switch a.kind {
	case "staff":
		a.gated, a.charge, a.element = true, power, 3
		a.flat = (a.root("charged_staff_attack_minimum_added_lightning_damage_per_stack") + a.root("charged_staff_attack_maximum_added_lightning_damage_per_stack")) / 2
		a.interval = a.root("charged_staff_buff_duration_per_stack_ms") / 1000
	case "winds":
		a.gated, a.charge = true, frenzy
		a.flat = (a.root("skill_charged_sword_buff_minimum_physical_damage") + a.root("skill_charged_sword_buff_maximum_physical_damage")) / 2
		a.interval = a.root("charged_sword_buff_duration_per_stack_ms") / 1000
	case "shock":
		a.gated, a.element = true, 3
		a.required = a.root("active_skill_requires_X_glory")
		a.glory = min(a.required, max(0, configured(m, "initialGlory", 0)))
		a.prepareGlory(m)
		a.perShock = a.root("active_skill_hundred_times_generates_glory_per_shock") / 100
		a.flat = (a.root("skill_buff_minimum_added_attack_lightning_damage_to_grant") + a.root("skill_buff_maximum_added_attack_lightning_damage_to_grant")) / 2
	case "intimidate":
		a.duration = a.root("warcry_intimidate_for_ms") / 1000
	}
}

func (a *actionSeries) earliest(f *fight) float64 {
	if a.kind == "corpseCloud" {
		if f.gems.availableCorpses() == 0 {
			return f.corpseReady()
		}
		return f.now
	}
	if a.reaction != nil {
		return a.reactionReady(f)
	}
	if !a.gated {
		return f.now
	}
	if a.granted() != "" && !a.banner {
		return a.grantReady(f)
	}
	if a.required > 0 {
		return a.gloryReady(f)
	}
	p := f.charges.pools[a.charge]
	if p.current >= 1 && a.owner.bonus("NoChargeSpend") == 0 {
		return f.now
	}
	return min(f.seconds, nextCharge(p.incoming, p.gainRate))
}

func (a *actionSeries) activateBuff(f *fight) {
	switch a.kind {
	case "staff", "winds":
		if f.now >= a.expires {
			a.stacks = 0
			a.expires = f.now
		}
		count := a.committed
		a.stacks += count
		a.used += count
		duration := a.interval * count * (1 + a.Root.Parts[0].Value(a.level, "skill_effect_duration_+%")/100)
		a.expires += a.owner.damage.Mods.Resolve("SkillDuration", nil).Apply(duration, modifier.Exact)
	case "shock":
		a.glory -= a.required
		a.used += a.required
		a.stacks = 1
		a.owner.ready = a.expires
	case "infernal", "intimidate", "fortify":
		a.empower(f)
	}
}

func (a *actionSeries) empower(f *fight) {
	power := a.owner.cryPower(f.cry.power)
	extra := f.breakCryIce(a.owner)
	if a.kind == "fortify" {
		step := a.root("shielding_cry_an_additional_empowered_attack_per_X_mp")
		limit := a.root("shielding_cry_an_additional_empowered_attack_per_X_mp_mp_cap")
		a.remaining = 1 + math.Floor(min(power, limit)/max(1, step)) + extra
		amount := a.root("shielding_cry_grant_X_guard_per_5_mp") * math.Floor(min(power, a.root("shielding_cry_grant_X_guard_per_5_mp_mp_cap"))/5)
		a.guard += amount
		a.guardSeconds = a.root("base_secondary_skill_effect_duration") / 1000
		if d := f.defence; d != nil {
			d.series.chainGuard = amount
			d.series.guardEnd = f.now + a.guardSeconds
		}
		return
	}
	step := a.root("warcry_empowers_per_X_monster_power")
	a.remaining = math.Floor(min(power, a.root("warcry_empowers_per_X_monster_power_mp_cap")) / max(1, step))
	if power > 0 {
		a.remaining = max(1, a.remaining) + extra
	}
}

func (a *actionSeries) exert(g *damageGroup) bool {
	if a.last == g && a.lastUse == g.uses {
		return true
	}
	if a.remaining <= 0 {
		return false
	}
	a.remaining--
	a.empowered++
	a.last, a.lastUse = g, g.uses
	return true
}

func (f *fight) applyChainBuffs(g *damageGroup, factor float64) {
	if len(f.chainState.active) == 0 || g.minion || g.automatic || !clientmeta.HasTag(g.id, "Attack") {
		return
	}
	for _, a := range f.chainState.active {
		if f.now >= a.expires {
			continue
		}
		if a.kind == "war" {
			g.damage = g.addTimedDamage(g.damage, [5]float64{}, a.child("base_skill_buff_attack_damage_+%_final_to_apply"))
		}
		a.empowerReaction(g)
		a.applyAttack(g, factor)
	}
}

func (a *actionSeries) addFlat(g *damageGroup, factor float64) {
	s := maps.Clone(g.damage.Stats)
	element := damageElements[a.element]
	scope := native.HitScope("melee", strings.ToLower(element))
	scope["melee"] = clientmeta.HasTag(g.id, "Melee")
	scope["projectile"] = clientmeta.HasTag(g.id, "Projectile")
	base := a.flat * a.stacks * s["AttackDamagePct"] / 100
	value := g.damage.Mods.Resolve("Damage", scope).Apply(base, modifier.Exact) * factor * (1 + s["CritChance"]*s["CritBonus"]/10000)
	s[element+"Average"] += value
	s["AverageDamage"] += value
	g.damage.Stats = s
	g.support.procs.extra[a.element] += value
}

func (f *fight) chainKill() {
	if f.gems.orders.leaveCorpses {
		f.gems.corpses++
	}
	f.explodeDarkness(true)
	f.furiousRemnant(true)
	for _, a := range f.chainState.active {
		if a.kind == "infernal" && f.now < a.expires {
			at := f.now + a.root("infernal_cry_explosion_delay_ms")/1000
			a.attack(f, 0, at, 1+a.child("infernal_cry_explosion_fire_damage_+%_final_per_corpse_power")*f.charges.enemyPower/100)
		}
	}
}

func (a *actionSeries) reportBuff(s map[string]float64, key string) {
	if a.required > 0 {
		s[key+"GloryRemaining"] = a.glory
		s[key+"GlorySpent"] = a.used
		s[key+"GloryGained"] = a.earned
	}
	if a.kind == "staff" || a.kind == "winds" {
		s[key+"StacksConsumed"] = a.used
		s[key+"BuffEnd"] = a.expires
	}
	if a.Root.Kind == "warcry" {
		s[key+"EmpoweredAttacks"] = a.empowered
		s[key+"GuardGranted"] = a.guard
	}
}

func (a *actionSeries) gloryReady(f *fight) float64 {
	period := math.Floor((f.now + timeEpsilon) / 2)
	a.gainGlory(a.gloryTick * (period - a.lastGain))
	a.lastGain = period
	missing := a.required - a.glory
	if missing <= timeEpsilon {
		return f.now
	}
	if a.gloryTick <= 0 {
		return f.seconds
	}
	return min(f.seconds, 2*(period+math.Ceil((missing-timeEpsilon)/a.gloryTick)))
}

func (a *actionSeries) applyAttack(g *damageGroup, factor float64) {
	if a.flat > 0 {
		a.addFlat(g, factor)
	}
	if a.kind == "infernal" && clientmeta.HasTag(g.id, "Melee") && a.exert(g) {
		var gain [5]float64
		gain[2] = a.root("infernal_cry_exerted_attack_all_damage_%_to_gain_as_fire_%")
		g.damage = g.addTimedDamage(g.damage, gain, 0)
	}
}
