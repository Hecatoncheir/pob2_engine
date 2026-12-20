package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Затраты списаны на старте. Незавершённое действие не создаёт
// снарядов, усиления или удара после конца расчётного окна.
func (f *fight) completeSequence(g *damageGroup, cast float64) {
	a := g.sequence
	if a.plunge != nil {
		a.channelBlades(f, cast)
		return
	}
	if a.kind == "staff" || a.kind == "winds" {
		a.committed = f.charges.consume(g, a.charge, f.charges.pools[a.charge].current)
	}
	end := f.now + cast
	f.until(min(end, f.seconds))
	if f.dead || end > f.seconds+timeEpsilon {
		return
	}
	g.uses++
	f.fromCast(g)
	f.completedSupports(g)
	f.runSequence(g)
	f.completeCry(g, 0)
}

func (f *fight) runSequence(g *damageGroup) {
	a := g.sequence
	if a.kind != "staff" && a.kind != "winds" {
		a.expires = f.now + a.duration
	}
	if a.reaction != nil {
		a.beginReaction(f)
		return
	}
	if a.granted() != "" {
		a.grant(f)
		return
	}
	switch a.kind {
	case "corpseCloud":
		f.createCorpseCloud(g)
	case "moon":
		a.bless(f)
	case "mortar":
		a.deployMortar(f)
	case "totem", "volcano", "wall":
		if a.kind == "totem" {
			a.expires = f.now + f.totemDuration(g, a.duration)
		}
		g.ready = max(g.ready, a.expires)
		a.deploy(f)
	case "storm":
		f.extraStrike(a.hits[0], 1)
		if g.damage.Stats["PerfectRelease"] > 0 {
			a.storm(f)
		}
	case "wolf":
		a.claws(f)
	case "stakes":
		a.stake(f)
	case "sand":
		a.dash(f)
	default:
		a.activateBuff(f)
	}
}

func (a *actionSeries) attack(f *fight, part int, at, weight float64) {
	if at > f.seconds+timeEpsilon || weight <= 0 {
		return
	}
	hit := a.hits[part]
	if radius, ok := hit.damage.Stats["ChainHitRadius"]; ok && a.impactOffset > radius+timeEpsilon {
		f.gems.add("ChainHitsOutsideArea", weight)
		return
	}
	if at <= f.now+timeEpsilon {
		f.extraStrike(hit, weight)
		return
	}
	f.queueAttack(scheduledAttack{at: at, hit: hit, factor: weight})
}

func (a *actionSeries) deploy(f *fight) {
	if a.interval <= 0 {
		return
	}
	if a.kind == "volcano" {
		f.extraStrike(a.hits[0], 1)
		count := a.child("base_number_of_projectiles") + a.root("ice_volcano_eruption_additional_ice_fragment_projectiles")
		a.attack(f, 1, f.now+a.delay, min(a.overlap, count))
	}
	for at := f.now + a.interval; at <= min(a.expires, f.seconds)+timeEpsilon; at += a.interval {
		switch a.kind {
		case "volcano":
			a.attack(f, 1, at+a.delay, min(a.overlap, a.child("base_number_of_projectiles")))
		case "wall":
			a.attack(f, 0, at, 1)
		case "totem":
			a.totem(f, at)
		}
	}
}

func (a *actionSeries) totem(f *fight, at float64) {
	n := min(a.overlap, max(1, a.child("base_number_of_projectiles")))
	a.attack(f, 0, at+a.delay, n)
	if len(a.hits) < 2 {
		return
	}
	if a.Root.ID == "ShockwaveTotemPlayer" {
		if a.ground {
			a.attack(f, 1, at, 1)
			a.ground = false
		}
		return
	}
	a.attack(f, 1, at+a.delay+a.explosionDelay, n)
}

func (a *actionSeries) storm(f *fight) {
	if a.interval <= 0 {
		return
	}
	// Следующее попадание возможно только на такте бури после окончания запрета.
	for at := f.now + a.delay; at <= min(a.expires, f.seconds)+timeEpsilon; at += a.interval {
		a.attack(f, 1, at, 1)
	}
	limit := max(1, int(a.child("stormhunt_maximum_number_of_storms_allowed")))
	a.stormEnds = append(a.stormEnds, a.expires)
	if len(a.stormEnds) >= limit {
		a.owner.ready = max(a.owner.ready, a.stormEnds[0]-a.owner.attackTime())
		a.stormEnds = a.stormEnds[1:]
	}
}

func (a *actionSeries) dash(f *fight) {
	scale := 1.0
	need := a.root("consume_x_time_infused_sand_to_trigger_sand_siege_time_freeze_on_use")
	if need > 0 && a.sand >= need && len(a.Linked) > 1 {
		a.sand -= need
		a.spent += need
		scale += a.root("damage_+%_final_if_this_skill_consumed_time_infused_sand") / 100
		if f.now >= f.chainState.freezeReady {
			effect := a.Linked[1]
			duration := a.value(effect, "base_skill_effect_duration") / 1000
			f.chainState.frozenUntil = f.now + duration
			f.chainState.freezeReady = f.now + a.value(effect, "time_freeze_resistance_duration_ms")/1000
			a.freeze += min(f.seconds-f.now, duration)
		}
	}
	f.extraStrike(a.hits[0], scale)
	for range int(a.owner.damage.Stats["SandStages"]) {
		f.extraStrike(a.hits[1], scale)
	}
}

func (f *fight) chainBoundary(at float64) float64 {
	for _, a := range f.chainState.active {
		if len(a.pickups) > 0 {
			at = min(at, a.pickups[0])
		}
		if a.next > 0 {
			at = min(at, a.next)
		}
	}
	return at
}

func (f *fight) chainEvents() {
	if f.dead {
		return
	}
	for _, a := range f.chainState.active {
		a.pickup(f)
		if a.next <= 0 || a.next > f.now+timeEpsilon {
			continue
		}
		a.next += a.period
		a.tick(f)
	}
}

func (a *actionSeries) tick(f *fight) {
	if a.reaction != nil {
		a.tickReaction(f)
		return
	}
	if a.creature != nil {
		a.basicAction(f)
		return
	}
	switch a.kind {
	case "mortar":
		a.mortarTick(f)
	case "shade":
		a.shade(f)
	case "copy":
		a.copyOnRoll(f)
	case "caltrops":
		a.scatter(f, false)
	}
}

func (a *actionSeries) available(now float64) bool {
	if a.cooldown == nil {
		return true
	}
	a.stock.refill(now, a.cooldown)
	return a.stock.stock > 0
}

func (a *actionSeries) shade(f *fight) {
	if !a.available(f.now) {
		return
	}
	a.stock.take(f.now, a.cooldown)
	a.owner.uses++
	f.mirrorShade(a)
	if a.death > 0 && a.death < a.duration {
		a.attack(f, 0, f.now+a.death, 1)
		a.owner.explodeShade(f, a.death)
	}
}

func (a *actionSeries) scatter(f *fight, travel bool) {
	count := a.root("skill_buff_grants_caltrops_on_dodge_X_triggers")
	start := a.root("skill_buff_grants_caltrops_on_dodge_first_trigger_at_%_dodge") / 100
	interval := a.root("skill_buff_grants_caltrops_on_dodge_trigger_interval_%_dodge") / 100
	if travel {
		count = a.root("skill_buff_grants_caltrops_on_travel_skill_X_triggers")
		start, interval = 0, 0
	}
	a.owner.uses++
	for i := range int(count) {
		a.attack(f, 0, f.now+(start+interval*float64(i))*a.rollTime+a.contact, 1)
	}
}

func (f *fight) triggerSequences(g *damageGroup, prior float64) {
	if len(f.chainState.active) == 0 || g.minion {
		return
	}
	for _, a := range f.chainState.active {
		if a.reaction != nil {
			a.reactionGlory(f, g, prior)
			a.onRelatedHit(f, g)
			continue
		}
		a.buildGlory(f, g, prior)
		if f.now < a.expires && clientmeta.HasTag(g.id, "Attack") && a.available(f.now) {
			a.onAttack(f, g)
		}
	}
}

func (a *actionSeries) gainGlory(amount float64) {
	amount = min(amount, a.required-a.glory)
	a.glory += amount
	a.earned += amount
}

func (a *actionSeries) onAttack(f *fight, g *damageGroup) {
	chance := min(1, g.damage.ExpectedHits())
	switch a.kind {
	case "wall", "blades":
		a.projectile(f, g, chance)
	case "intimidate", "fortify":
		a.cryHit(f, g, chance)
	case "staff", "winds":
		if a.last != g || a.lastUse != g.uses {
			a.last, a.lastUse = g, g.uses
			a.attack(f, 0, f.now, 1)
		}
	case "shock":
		if clientmeta.HasTag(g.id, "Melee") && a.credit.take(chance) > 0 {
			a.stock.take(f.now, a.cooldown)
			a.attack(f, 0, f.now, 1)
		}
	}
}

func (a *actionSeries) projectile(f *fight, g *damageGroup, chance float64) {
	if !clientmeta.HasTag(g.id, "Projectile") {
		return
	}
	if a.kind == "wall" {
		if a.cross {
			a.attack(f, 1, f.now, chance)
		}
		return
	}
	if a.credit.take(chance) == 0 || !f.spendSequenceWard(a.Linked[0].Timing(a.level).Cost["Ward"]) {
		return
	}
	a.stock.take(f.now, a.cooldown)
	a.attack(f, 0, f.now+a.delay, 1)
}

func (f *fight) travelChains(g *damageGroup) {
	if len(f.chainState.active) == 0 || !clientmeta.HasTag(g.id, "Travel") {
		return
	}
	for _, a := range f.chainState.active {
		if a.kind == "caltrops" {
			a.scatter(f, true)
		}
	}
}

func (a *actionSeries) buildGlory(f *fight, g *damageGroup, prior float64) {
	if a.banner && clientmeta.HasTag(g.id, "Attack") {
		a.gainGlory(a.perHit * f.charges.enemyPower * g.damage.ExpectedHits())
	}
	if a.perShock > 0 {
		a.gainGlory(a.perShock * g.damage.Events(prior).Shock)
	}
}

func (a *actionSeries) cryHit(f *fight, g *damageGroup, chance float64) {
	tag := "Melee"
	if a.kind == "fortify" {
		tag = "ShieldSkill"
	}
	if clientmeta.HasTag(g.id, tag) && a.exert(g) {
		a.attack(f, 0, f.now, chance)
	}
}
