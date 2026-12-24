package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

const eventLimit = 20000

func (f *fight) stack(g *damageGroup) float64 {
	for len(f.fire) > 0 && f.fire[0].expires <= f.now+1e-9 {
		f.currentFire -= f.fire[0].amount
		f.fire = f.fire[1:]
	}
	prior := max(0, f.currentFire)
	amount := g.damage.FireStack()
	amount *= f.flammabilityFactor(g)
	if amount <= 0 {
		return prior
	}
	n := max(1, g.damage.Target.HitsPerUse)
	f.fire = append(f.fire, fireEntry{f.now + clientmeta.Ailments().FlammabilitySeconds, n * amount})
	f.currentFire += n * amount
	f.peak = max(f.peak, f.currentFire)
	prior += amount * (n - 1) / 2
	g.fireSum += prior
	return prior
}

func (f *fight) charge(b *triggerBank, base float64) {
	b.generated += base * b.gain
	b.energy += base * b.gain
	if b.cost > 0 {
		b.energy = min(b.energy, b.capacity)
		f.invoke(b)
		return
	}
	if b.energy+1e-9 < b.capacity {
		return
	}
	b.energy = b.capacity * b.refund
	f.fireBank(b)
}

func (f *fight) fireBank(b *triggerBank) {
	b.fired++
	for _, spell := range b.spells {
		if f.now+1e-9 < spell.ready {
			f.blocked++
			continue
		}
		if !f.pay(spell) {
			continue
		}
		spell.ready = f.now + spell.damage.Stats["Cooldown"]
		spell.uses++
		if spell.blockHex != nil {
			spell.blockHex.cast(f)
			continue
		}
		f.strike(spell, f.charges.plan(spell).factor*(1+spell.mysticMore/100))
	}
}

func (f *fight) strikeOnce(g *damageGroup, factor float64) {
	f.resolveStrike(g, factor, 0, 0)
}

func (f *fight) resolveStrike(g *damageGroup, factor, bleedChance, bleedMore float64) {
	if factor <= 0 {
		return
	}
	if f.parriedAttack(g, factor, bleedChance, bleedMore) {
		return
	}
	if g.support.dazzle && f.now < f.control.dazedUntil {
		f.dazzlingStrike(g, factor, bleedChance, bleedMore)
		return
	}
	f.applyStrike(g, factor, bleedChance, bleedMore)
}

func (f *fight) applyStrike(g *damageGroup, factor, bleedChance, bleedMore float64) {
	factor = f.startStrike(g, factor*g.torrent.strike(f, g.damage.Stats), bleedChance, bleedMore)
	original := g.damage
	g.applyPact(factor)
	f.afterFlash(g)
	g.applyConduit(f.mana.current, factor)
	f.empowerWhispers(g, factor)
	g.applyMark(f.frost.mark.cold(f.now)+f.gems.moon.at(f.now), factor)
	g.damage = g.armour.empower(f.againstArmour(g)).Scaled(factor)
	g.damage = g.empoweredCritical(g.damage, factor)
	g.damage = f.charges.criticalHit(g, g.damage)
	g.damage = f.grantHit(g, g.lightningShot(g.damage))
	f.applyChainBuffs(g, factor)
	f.standardDamage(g)
	g.squireBonus()
	f.rewards.fireAttack(g, f.now, factor)
	f.strikeImpale(g)
	boost := f.vampiricBoost(g, factor)
	f.exposure.apply(g, f.now)
	if len(f.hazards.exposures)+len(f.coldExposure.windows)+len(f.lightningExposure.windows) > 0 || f.hazards.electric.jolt.stacks > 0 {
		g.applyExposure(f.applyElementalExposure(g.damage))
	}
	if d, changed := f.siphonedResistances.apply(g.damage, f.now); changed {
		g.applyExposure(d)
	}
	f.applyBlockHexes(g)
	f.applyHandHexes(g)
	f.applyStance(g)
	f.weakness.hit(g, f.now)
	f.applyRiven(g)
	f.consumeGemStates(g)
	ignited := f.burnBeforeHit(g)
	f.trackFinishing(g, bleedChance, bleedMore)
	f.revelryHit(g, bleedChance, bleedMore)
	f.trackMarkedBleed(g, bleedChance, bleedMore)
	f.bloodstone.hit(g)
	f.recordPhysicalHit(g)
	prior := f.stack(g)
	f.recordBurn(g.damage, prior)
	f.poisonHit(g)
	f.decayAttack(g)
	if g.pulses != nil && g.damage.IgniteBase() > 0 {
		g.ignitions = append(g.ignitions, native.FireAttempt{At: f.now, Prior: prior})
	}
	f.remnantHit(g.damage.Stats)
	if g.pulses != nil && g.pulses.effigy != nil {
		g.damage = original
		return
	}
	if v := g.packFlicker; v != nil {
		v.hit(g.damage.DamageOnHit()*g.damage.ExpectedHits(), f.gems.stats)
	}
	f.shareWhispers(g)
	contact := f.dashContact(g)
	f.arenaHit(g, g.damage, bleedChance, bleedMore, 1)
	if contact {
		f.finishDash(g)
	}
	f.drainBoosted(g, g.damage, boost)
	f.afterStrike(g, prior, factor, bleedChance, ignited)
	g.damage = original
	g.applyHand(f)
}

func (f *fight) direct(g *damageGroup, prior float64) {
	f.ragingProjectileHit(g)
	frozen := f.frost.hit(g.damage, f.now, f.seconds)
	if frozen {
		f.charges.frozen(f.now)
		f.chargedGround(f.now)
	}
	f.expression.trigger(f.now, g)
	f.palmContact(g)
	f.charges.onHit(f.now, g)
	f.supportHit(g)
	f.bladeTriggers(g)
	f.bellContact(g)
	f.barbedHit(g)
	f.directControl(g)
	f.skillAfterHit(g)
	f.triggerSequences(g, prior)
	f.voltaicHit(g)
	f.hitWindows(g, prior, frozen)
	f.openExposure(g, prior, frozen)
	if v := f.hitRage(g); v > 0 && f.now+timeEpsilon >= f.rageReady {
		if chance := min(1, g.damage.ExpectedHits()); chance > 0 {
			if g.bonus("RageOnHit") > 0 && g.effects.maxRage.take(chance*g.bonus("MaximumRageChance")/100) > 0 {
				f.rage.restore(f.rage.cap)
			} else {
				f.rage.restore(v * chance)
			}
			f.rageReady = f.now + clientmeta.Recovery().RageInterval
		}
	}
	if n := g.bonus("MeleeAxeRage") + g.bonus("MeleeFrenzyRage"); n > 0 {
		if g.effects.maxRage.take(g.bonus("MaximumRageChance")/100) > 0 {
			n = f.rage.cap
		}
		f.rage.restore(n)
	}
	if len(f.banks) == 0 {
		return
	}
	e := g.damage.Events(prior)
	for _, b := range f.banks {
		gain := b.fromHit(e, frozen)
		if !b.override && b.profile.Melee > 0 && clientmeta.HasTag(g.id, "Melee") && clientmeta.HasTag(g.id, "Attack") {
			gain += b.power * b.profile.Melee * g.damage.ExpectedHits()
		}
		f.charge(b, gain)
	}
}

// Каждое применение имеет свой срок жизни. При нехватке маны повторяем
// попытку на следующем шаге, не считая отсутствующих существ живыми.
func (f *fight) summon(slot *summonSlot) {
	g := slot.group
	s := g.damage.Stats
	cast := s["SummonSeconds"]
	if f.now+cast > f.seconds+1e-9 {
		slot.ready = f.seconds
		return
	}
	start := f.now
	paid := f.pay(g)
	charged := paid && slot.boosted && f.charges.consume(g, power, 1) > 0
	f.until(min(f.seconds, f.now+cast))
	if f.dead {
		return
	}
	slot.ready = f.now
	if !paid {
		for _, other := range slot.companions {
			other.ready = max(other.ready, f.now)
		}
		return
	}
	g.minionSeconds = f.seconds
	duration := s["MinionLifetime"]
	slot.ready = f.now + duration
	weight, count := 1.0, 1.0
	if charged {
		weight += g.enhance(1) * s["EmpowermentBonus"]
		for _, other := range slot.companions {
			if other.ready <= start+1e-9 {
				count++
				weight++
				other.ready = slot.ready
			}
		}
	}
	g.uses++
	f.record(g, "summon", 0, 0)
	g.huskGround(slot.ready, f.seconds)
	g.summonedHits(f.now, min(f.seconds-f.now, duration), weight, count, f.seconds)
}

func (f *fight) throwTrap(g *damageGroup, cast float64) {
	end := f.now + cast
	if end > f.seconds+1e-9 {
		f.until(f.seconds)
		return
	}
	paid := g.spendUse(f)
	extra := f.extraTraps(g, paid)
	f.until(min(f.seconds, end))
	if paid && !f.dead {
		g.uses++
		f.completedSupports(g)
		f.placeThrow(g, extra)
	}
}

func (f *fight) castTime(g *damageGroup) float64 {
	if g.kinetic != nil {
		return g.attackTime()
	}
	if g.rite != nil && (g.rite.id == riftAction || g.rite.id == mirageAction) {
		return g.damage.Stats["CastSeconds"]
	}
	cast := f.passivePeriod(g, g.attackTime()) / f.bannerSpeed(g)
	cast = f.tailwindTime(g, cast)
	cast = f.demonTime(g, f.formTime(g, cast))
	if g.sequence != nil && g.sequence.kind == "wolf" {
		cast /= g.sequence.clawSpeed()
	}
	s := g.damage.Stats
	bonus := s["FullManaCastSpeedPct"]
	if bonus == 0 || !clientmeta.IsSpell(g.id) {
		return cast
	}
	base := max(1, 100+s["CastSpeedWithoutFullMana"])
	current := base
	if f.mana.current >= s["Mana"] && s["Mana"] > 0 {
		current += bonus
	}
	return cast * (base + s["InitiallyFullMana"]*bonus) / current
}

func (f *fight) act(g *damageGroup) {
	if g.id == detonateID {
		f.castDetonate(g)
		return
	}
	if g.cyclone != nil {
		f.cycloneStep(g)
		return
	}
	if g.damage.Stats["CoreSeconds"] > 0 {
		f.castCore(g)
		return
	}
	if g.rite != nil {
		f.castRite(g)
		return
	}
	if g.drill != nil {
		f.perforateStep(g)
		return
	}
	normal := f.castTime(g)
	if g.charge.Kind == "eviscerate" {
		normal /= 1 + g.charge.RepeatSpeed/100
	}
	cast := f.charges.skillTime(g, normal)
	if !f.beginStrike(g, cast) {
		return
	}
	f.charges.upkeep.timeSaved += normal - cast
	if g.sequence != nil {
		f.completeSequence(g, cast)
		return
	}
	f.planStrikes(g, cast)
}

func (f *fight) beginStrike(g *damageGroup, cast float64) bool {
	if g.link != nil {
		f.throwTrap(g, cast)
		return false
	}
	if g.blades != nil {
		f.bladeStep(g)
		return false
	}
	if !f.loadBolt(g) {
		return false
	}
	if !f.waitMana(g) {
		return false
	}
	if !f.startAction(g) {
		f.until(min(f.seconds, f.now+cast))
		return false
	}
	g.resetCryTravel(f.now)
	f.payReaction(g)
	f.exertSquire(g)
	f.applyGift(g, cast)
	f.raiseChannelShield(g, cast)
	g.channelResolve(f.now, cast)
	f.shiftAction(g)
	f.consumeAmmo(g)
	if (f.hazards.active || f.independent) && g.charge.Kind != "warcry" {
		g.ready = f.now + f.passive.affinity.cooldown(f.now, g.damage.Stats["Cooldown"], f.passive.stats)
		g.spendReserve(f.now)
		g.spendPassive(f.now, cast)
	}
	if f.now+cast > f.seconds+1e-9 {
		g.unfinished++
	}
	return true
}

type surgeCast struct {
	elemental, chaos bool
	gemini           [2]bool
}

func (f *fight) repeatStrikes(g *damageGroup, plan strikePlan, cast float64, surges surgeCast, apparition bool) {
	if v := g.packFlicker; v != nil {
		v.kills = 0
		v.radius = v.base
		v.extra = 0
	}
	for i := 0; i <= plan.repeats && f.steps < eventLimit; i++ {
		end := f.now + cast
		f.until(min(f.seconds, end))
		if f.dead {
			break
		}
		if g.kinetic != nil && g.kinetic.interrupted {
			f.finishKineticInterruption(g)
			return
		}
		if end > f.seconds+1e-9 {
			break
		}
		rapid := 0
		if i == 0 {
			if g.kinetic == nil {
				rapid = g.openSeals(f.now, &plan) + f.unseal(g, cast)
			}
			plan.factor = f.ancestor(g, plan.factor)
			g.uses++
			f.fromCast(g)
			f.travelChains(g)
			f.completedSupports(g)
			f.raiseConstructs(g)
		}

		strike := plan
		if g.charge.Kind == "eviscerate" {
			strike.factor *= 1 + float64(i)*g.damage.Stats["EviscerateMorePerStrikePct"]/100
		}
		f.finishStrike(g, strike, surges, apparition && i == 0)
		surges = surgeCast{}
		f.completeCry(g, i)
		if g.kinetic != nil {
			return
		}
		f.strikeRepeats(g, strike, i, rapid)
		if !g.packFlicker.extend(&plan) {
			break
		}
		cast = rules.Number("repeat_period", g.damage.Stats["Speed"], g.charge.RepeatSpeed)
	}
}

func (f *fight) finishStrike(g *damageGroup, plan strikePlan, surges surgeCast, apparition bool) {
	if g.id == galvanicFieldGem {
		f.fieldOrb.group = g
		f.fieldOrb.armed = true
		g.ready = f.seconds + 1
		return
	}
	if g.mushrooms != nil {
		g.mushrooms.plant(f, g, plan.factor)
		return
	}
	if g.kinetic != nil {
		factor, ok := f.kineticFactor(g)
		if !ok {
			return
		}
		plan.factor *= factor
	}
	f.completeImpact(g, plan)
	if surges.elemental {
		f.charges.surge.blast(g)
	}
	if surges.chaos {
		g.chaosSurgeDamage += f.charges.chaosSurge.blastDamage(g, chaosSurgeGem, "")
	}
	f.gemini.blast(g, surges.gemini)
	if apparition {
		copy := *g
		copy.automatic = true
		f.strike(&copy, 1)
		g.strikes, g.weight, g.lastHit = copy.strikes, copy.weight, copy.lastHit
		g.groundBonus = copy.groundBonus
	}
}

func (f *fight) completeImpact(g *damageGroup, plan strikePlan) {
	f.activateDetonators(g)
	f.breakObjects(g)
	f.terrainContact(g)
	if g.slamImpact() {
		f.strike(g, plan.factor)
	}
	f.finishGift(g, plan.factor)
	f.placeChargedGround(g)
	f.worldcutterImpact(g)
	f.slamWaves(g, plan.factor)
	f.aftershocks(g, plan.factor)
	f.cascadeSupport(g, plan.factor)
	f.seismicWaves(g, plan.factor)
	if g.kinetic == nil && g.effects.echo.take(min(100, g.bonus("ReadyEcho"))/100) > 0 {
		f.strike(g, plan.factor)
	}
	if g.bonus("EchoForged") > 0 && clientmeta.HasTag(g.id, "Strike") {
		f.strike(g, plan.factor)
	}
}

// Повторяется попадание, без оплаты, смены шага серии или повторного применения умения.
func (f *fight) aftershocks(g *damageGroup, factor float64) {
	chance := g.bonus("AftershockChance") + g.bonus("TremorExpectedPct") + math.Floor(g.attackTime()*4)*g.bonus("AftershockPerQuarter")
	if chance <= 0 || g.automatic || g.minion || factor <= 0 {
		return
	}
	hits := g.aftershock.take(chance / 100)
	for range int(hits) {
		f.strikeOnce(g, factor*g.aftershockFactor())
		f.placeAftershockGround(g)
	}
	g.aftershocks += hits
}

type slamCascade struct {
	uses, created, hits, overlap int
	specified                    bool
}

func (f *fight) cascadeStrike(g *damageGroup, factor float64) {
	count := int(g.bonus("CascadeAftershocks"))
	if count <= 0 || g.automatic || g.minion || !clientmeta.HasTag(g.id, "Slam") || clientmeta.HasTag(g.id, "CreatesFissure") {
		return
	}
	c := &f.cascade
	c.uses++
	if c.uses%3 != 0 {
		return
	}
	c.created += count
	// Толчки возникают в трёх разных областях. Попадания зависят от положения цели.
	for range min(count, c.overlap) {
		f.strikeOnce(g, factor)
		f.placeAftershockGround(g)
		c.hits++
		g.aftershocks++
	}
}

func (c slamCascade) report(r *calculation.Result) {
	if c.created == 0 {
		return
	}
	r.Stats["CascadeAftershocks"] = float64(c.created)
	r.Stats["CascadeAftershockHits"] = float64(c.hits)
	if !c.specified {
		missing(r, "cascadeOverlap", "Укажите, сколько дополнительных толчков каждого третьего удара задевает цель (0–3).")
	}
}

func (f *fight) consumeAmmo(g *damageGroup) {
	if g.grenade != nil {
		g.grenade.refill(f.now, g.damage.Stats)
		f.useOrdnance(g.grenade, g.damage.Stats)
	}
	if g.damage.Stats["BoltCount"] > 0 && g.damage.Stats["HailInterval"] == 0 {
		if f.freeBolt(g) {
			return
		}
		g.ammoCredit += g.damage.Stats["AmmoSaveChance"]
		if g.ammoCredit >= 100 {
			g.ammoCredit -= 100
			g.damage.Stats["SavedBolts"]++
		} else {
			f.magazine.left--
		}
	}
}

func (f *fight) run(manual, summons []*damageGroup, period float64) {
	slots := summonSlots(summons)
	cooldown := cycleCooldown(manual)
	nextCycle := f.seconds
	if len(manual) > 0 {
		nextCycle = 0
	}
	for !f.dead && f.now+1e-9 < f.seconds && f.steps < eventLimit {
		f.steps++
		g := earliest(slots)
		if g != nil && g.ready <= f.now+1e-9 {
			f.summon(g)
			continue
		}
		command := f.nextCommand()
		if command != nil && command.ready <= f.now+1e-9 {
			f.command(command)
			continue
		}
		if f.now+timeEpsilon < nextCycle {
			nextCycle = f.waitForCycle(manual, g, command, nextCycle)
			continue
		}
		// Восстановление начинается при оплате. Ожидание маны перед
		// единственным ручным умением сдвигает и начало следующего цикла.
		before, start := f.manaWait, f.now
		f.charges.upkeep.timeSaved = 0
		skipped := f.cycle(manual)
		nextCycle = start + max(cooldown, period-skipped-f.charges.upkeep.timeSaved) + (f.manaWait - before)
		if skipped > 0 && nextCycle <= start+timeEpsilon {
			nextCycle = f.seconds
		}
		if f.hazards.active || f.independent {
			nextCycle = f.nextUse(manual)
		}

	}
	for _, g := range manual {
		g.rate = rules.Number("pulse_rate", g.strikes, f.seconds)
	}
}

func (f *fight) waitForCycle(manual []*damageGroup, summon *summonSlot, command *specialAttack, nextCycle float64) float64 {
	at := min(f.seconds, nextCycle)
	if summon != nil {
		at = min(at, summon.ready)
	}
	if command != nil {
		at = min(at, command.ready)
	}
	if len(f.gems.khatal.timers) > 0 {
		f.until(f.nextCooldownEvent(at))
		return f.nextUse(manual)
	}
	f.until(at)
	return nextCycle
}

func (f *fight) cycle(manual []*damageGroup) float64 {
	var skipped float64
	for _, g := range manual {
		if f.dead || f.now+1e-9 >= f.seconds || f.steps >= eventLimit {
			break
		}
		f.steps++
		if !g.shattering.ready(f.bloodstone.current) {
			skipped += g.attackTime()
			continue
		}
		if !g.bell.ready(f.now) || !f.readyFor(g) {
			continue
		}
		f.act(g)
		f.overchannel.finish(g, f.now)
		f.dreamersWrath()
	}
	return skipped
}

func (f *fight) readyFor(g *damageGroup) bool {
	if g.id == detonateID {
		return f.detonateReady() <= f.now+timeEpsilon
	}
	if g.rite != nil && g.rite.id == verisiumAction && !f.readyForVerisium(g) {
		return false
	}
	if f.needsThrownWeapon(g) {
		return false
	}
	if g.charge.Kind == "eviscerate" && !f.readyForEviscerate(g) {
		return false
	}
	if g.commandOrder != nil && f.now >= g.commandOrder.stop {
		g.ready = f.seconds
		return false
	}
	if g.cryWait() > f.now+timeEpsilon || f.blockedBySupport(g) {
		return false
	}
	if g.sequence != nil && g.sequence.earliest(f) > f.now+timeEpsilon {
		return false
	}
	return f.attackStockReady(g)
}

func (f *fight) attackStockReady(g *damageGroup) bool {
	if g.grenade != nil {
		return f.stockReady(g.grenade, g.damage.Stats)
	}
	if g.link != nil {
		return f.stockReady(&g.link.useStock, g.damage.Stats)
	}
	if !f.hazards.active && !f.independent {
		return true
	}
	return f.readyWithCharges(g)
}

func earliest(groups []*summonSlot) *summonSlot {
	var g *summonSlot
	for _, v := range groups {
		if g == nil || v.ready < g.ready {
			g = v
		}
	}
	return g
}

func (f *fight) finish(groups []*damageGroup, r *calculation.Result) {
	s := r.Stats
	if f.armour != nil {
		f.armour.report(s, f.seconds)
	}
	if p := f.mana.presence; p != nil {
		s["ConduitPresenceSeconds"] = p.duration(0, f.seconds)
	}
	f.cascade.report(r)
	if f.winds != nil {
		s["WindBladesActivated"] = f.rewards.wind.activated
	}
	if s["DashMissingLife"] > 0 {
		missing(r, "enemyFinalLife", "Для скорости потери здоровья от рывка укажите максимум здоровья противника.")
	}
	f.perfection.report(s)
	f.report(s)
	f.gems.night.report(s)
	f.finishDefence(s)
	f.reportSequences(s)
	f.recent.report(s)
	if r.Modifiers.Resolve("ShareLeech", nil).Known {
		s["CompanionLifeLeechGenerated"] = f.life.generated
	}
	s["TriggerCooldownMisses"] = f.blocked
	for _, g := range groups {
		g.reportTimeline(s, f.seconds)
		if g.special != nil && s["UndeathArchonExpectedSeconds"] > 0 {
			// Средневзвешенная доля усиления за время боя с учётом запрета повторной активации.
			pct := f.passive.effects.archonDamage * s["UndeathArchonExpectedSeconds"] / f.seconds
			g.special.total.hits *= 1 + pct
			g.special.total.chaos *= 1 + pct
			g.special.total.bonus *= 1 + pct
			g.special.gasDPS *= 1 + pct
		}
	}
	f.resourceIssues(groups, r)
}

func (f *fight) resourceIssues(groups []*damageGroup, r *calculation.Result) {
	f.shieldIssues(r)
	if f.manaWait > 0 {
		if len(groups) > 0 && groups[0].uses == 0 {
			diagnostic(r, "resource", "rotation.cost", "За время боя маны не хватило ни на одно завершённое применение.")
		} else {
			diagnostic(r, "calculated", "rotation.cost", fmt.Sprintf("Из-за нехватки маны герой ждал восстановления %.2f с. За это время урон от новых применений не начислялся.", f.manaWait))
		}
	}
	if f.rageMisses > 0 {
		diagnostic(r, "resource", "rotation.rage", "Часть применений пропущена из-за нехватки ярости. Проверьте начальную ярость и её восстановление.")
	}
	if f.flaskMisses > 0 {
		diagnostic(r, "resource", "rotation.flask", "Часть применений пропущена из-за нехватки зарядов флакона маны.")
	}
	if f.poolMisses > 0 {
		diagnostic(r, "resource", "rotation.cost", "Часть применений пропущена из-за нехватки маны или здоровья. Увеличьте восстановление или уменьшите затраты.")
	}
}

func (g *damageGroup) reportTimeline(s map[string]float64, seconds float64) {
	if g.casterSlot > 0 {
		g.reportCaster(s, seconds)
		return
	}
	g.reportTheft(s, seconds)
	if g.damage.Stats["MortarInterval"] > 0 {
		g.rate = g.strikes / seconds
		g.reportHits(s, fmt.Sprintf("Group%d", g.index))
		return
	}
	if g.actor != nil {
		g.rate = g.weight / seconds
		return
	}
	prefix := fmt.Sprintf("Group%d", g.index)
	g.reportBolts(s, prefix)
	g.support.report(s, prefix)
	g.reportGas(s)
	g.ground.report(s, prefix)
	g.spectral.report(s, prefix)
	g.barbs.report(s, prefix)
	g.reportTiming(s, prefix)
	g.bell.report(s, prefix, seconds)
	g.reportSmallFlasks(s, prefix, seconds)
	g.reportSeals(s, prefix)
	if g.vampiricHits > 0 {
		s[prefix+"VampiricHits"] = g.vampiricHits
	}
	if g.aftershocks > 0 {
		s[prefix+"Aftershocks"] = g.aftershocks
	}
	g.reportGrenade(s, prefix, seconds)
	g.reportActions(s, prefix, seconds)
	g.reportUses(s, prefix)
	g.finishEvents(s, prefix, seconds)
}

func (g *damageGroup) reportUses(s map[string]float64, prefix string) {
	if g.damage.Stats["SocketedTrap"] > 0 {
		s[prefix+"SocketedTrapUses"] += g.uses
	} else {
		s[prefix+"Uses"] += g.uses
	}
	if g.unfinished > 0 {
		s[prefix+"Unfinished"] += g.unfinished
	}
	g.reportHits(s, prefix)
	if g.pulses != nil {
		s[prefix+"PulseHits"] = g.strikes
		s[prefix+"PulseInterval"] = g.pulses.interval
	}
	if g.chargedUses > 0 {
		s["ChargedUses"] += g.chargedUses
	}
	if g.strikes > g.uses && g.damage.Stats["SequencePart"] == 0 {
		s["RepeatedStrikes"] += g.strikes - g.uses
	}

}

func (g *damageGroup) reportActions(s map[string]float64, prefix string, seconds float64) {
	if g.minion {
		s[prefix+"MinionCount"] = g.damage.Stats["MinionCount"]
		s[prefix+"MinionLevel"] = g.damage.Stats["MinionLevel"]
	}
	if g.minion && g.damage.Stats["SummonSeconds"] == 0 && g.rate > 0 {
		s[prefix+"MinionActiveSeconds"] = g.aliveUntil(seconds)
		if g.pack != nil {
			g.pack.report(s, prefix, seconds)
		}
	}
	if g.minion && g.damage.Stats["SummonSeconds"] > 0 {
		s[prefix+"SummonedAttacks"] = g.damage.Stats["SummonedAttacks"]
	}
	if g.basic != nil {
		g.basic.report(s, g.index)
	}
	g.cyclone.report(s, prefix, seconds)
	g.shattering.report(s, g.index)
	if g.blades != nil {
		g.blades.report(s, g, seconds)
	}
	if g.series != nil {
		g.series.report(s, g, seconds)
	}
	if g.stanceBonus > 0 {
		s["BrokenStanceDamage"] += g.stanceBonus
	}
	if g.link != nil {
		g.link.report(s, g.index, seconds)
	}
}

func (g *damageGroup) finishEvents(s map[string]float64, prefix string, seconds float64) {
	for _, w := range g.waves {
		g.countWave(w, seconds)
	}
	if g.special != nil {
		g.special.finish(s, seconds)
	}
	if g.presence != nil {
		s[prefix+"ConduitDPS"] = g.minionDamagePart().chaos
	}
	if g.automatic {
		g.rate = rules.Number("pulse_rate", g.strikes, seconds)
		s["TriggeredCasts"] += g.uses
		s[prefix+"TriggeredCasts"] += g.uses
	}
	if g.damage.FireStack() > 0 {
		prior := g.fireSum / math.Max(1, g.strikes)
		g.damage.PriorFlammability = &prior
	}
}

func (g *damageGroup) reportHits(s map[string]float64, prefix string) {
	if g.dot != nil {
		s[prefix+"DotSeconds"] += g.dot.seconds
	}
	if g.crystals != nil {
		g.crystals.report(s, prefix)
	}
	_, hit := g.damage.Stats["HitDPS"]
	if (!hit && !isPalmSkill(g.id)) || g.link != nil || g.minion || g.blades != nil {
		return
	}
	s[prefix+"Strikes"] += g.strikes
	if g.strikes <= 0 {
		return
	}
	if prev, ok := s[prefix+"FirstHitSeconds"]; !ok || g.firstHit < prev {
		s[prefix+"FirstHitSeconds"] = g.firstHit
	}
	s[prefix+"LastHitSeconds"] = max(s[prefix+"LastHitSeconds"], g.lastHit)
}

func (f *fight) startStrike(g *damageGroup, factor, bleedChance, bleedMore float64) float64 {
	factor *= f.overchannelFactor(g) * f.gems.predator.factor(f.now)
	factor *= f.gems.pillars.meleeFactor(g, f.now) * (1 + g.stock.bonus/100)
	factor *= f.leylineFactor(g) * f.mountainHit(g) * f.demonFactor(g)

	factor *= f.gems.spellFactor(g, f.now) * f.gems.offers.spellFactor(g, f.now)
	factor *= f.sniperFactor(g) * f.morriganFactor(g)
	if g.dot != nil {
		g.dot.apply(f.now, g.damage.Stats["Duration"], f.seconds)
		ms := g.damage.Stats["Duration"] * 1000
		f.gains.hinder.start(f.now, f.seconds, ms, g.bonus("HinderingDot"))
		f.gains.chaosFreeze.start(f.now, f.seconds, ms, g.bonus("FreezeDot"))
	}
	if g.strikes == 0 {
		g.firstHit = f.now
	}
	g.lastHit = f.now
	f.recent.strike(g, f.seconds-f.now)
	factor *= f.perfection.factor(f.now)
	factor *= 1 + g.damage.Stats["StakesPerImpalePct"]*float64(len(f.hazards.impales.stored))/100
	factor = f.passiveHit(g, factor*g.supportFactor()*f.consumeFreezeForDamage(g))
	if g.flask.bleed > 0 {
		bleedMore += g.flask.bleed * (1 + bleedMore/100)
	}
	bleedChance = f.sacramentBleed(g, factor, bleedChance, bleedMore)
	if g.flask.bleeds != nil {
		g.flask.bleeds.Add(g.damage.Scaled(factor), f.now, bleedChance, bleedMore)
	}
	if g.drill != nil {
		f.perforateBleed(g, factor, bleedChance, bleedMore)
	} else if g.series != nil && g.series.blood != nil {
		g.series.blood.Add(g.damage.Scaled(factor), f.now, bleedChance, bleedMore)
	}
	f.recordStrike(g, factor)
	g.strikes++
	g.weight += factor
	g.groundBonus += f.ground.bonusAt(f.now) * factor
	return factor
}

func (f *fight) activateDetonators(g *damageGroup) {
	s := g.damage.Stats
	if s["DetonatingStages"] < s["DetonatingStageLimit"] {
		return
	}
	detonator := s["GrenadeDetonator"] > 0 || clientmeta.HasTag(g.id, "Detonator")
	if detonator {
		f.detonateCluster()
		f.detonateTips(g)
		f.tickLances(true)
		f.igniteOil()
	}
	if detonator && len(f.bolts.armed) > 0 {
		f.triggerStorm(0, true)
	}
	if g.detonator {
		f.detonate()
	} else if detonator {
		f.explodeClouds()
	}
	if len(f.attacks) > 0 && (g.series == nil || g.series.id != "ExplosiveSpearPlayer") && detonator {
		f.releaseAttacks(true)
	}
}

func (f *fight) readyWithCharges(g *damageGroup) bool {
	if f.canBypassArrows(g) {
		return true
	}
	if g.charge.Kind == "warcry" && f.independent && g.bonus("CryRageCost") > 0 {
		return f.now+timeEpsilon >= g.ready || f.rage.current >= g.bonus("CryRageCost")+f.rageCost
	}
	if g.charge.Kind == "warcry" && f.independent && f.charges.pools[endurance].current >= 1 && g.bonus("NoChargeSpend") == 0 {
		return true
	}
	return g.ready <= f.now+1e-9
}

func (f *fight) strikeRepeats(g *damageGroup, plan strikePlan, i, rapid int) {
	if i == 0 {
		f.cascadeStrike(g, plan.factor)
		f.cascadeOfferings(g, plan.factor)
		f.repeatBarrage(g, plan.factor)
		for range rapid {
			f.strike(g, plan.factor*(1+g.bonus("RepeatDamage")/100))
		}
	}
}

func (f *fight) planStrikes(g *damageGroup, cast float64) {
	surges := surgeCast{
		elemental: f.charges.surge.use(g, f.now),
		chaos:     f.charges.chaosSurge.use(g, f.now),
		gemini:    f.gemini.use(g, f.now),
	}
	plan := f.charges.plan(g)
	plan.factor *= (1 + g.magic.penalty/100) * (1 + g.magic.dark)
	f.consumeFrenzyForStrike(g)
	if g.rageFactor > 0 && clientmeta.HasTag(g.id, "Attack") {
		plan.factor *= g.rageFactor
	}
	apparition := g.kinetic == nil && f.apparition(g)
	plan.factor *= f.parry.consume(g.damage.Stats)
	plan.factor *= f.sacrificeForSpell(g) * (1 + g.mysticMore/100)
	// KeywordPopups, Repeating Skills. Удержание не может повторяться.
	if g.kinetic != nil {
		plan.repeats = 0
		f.repeatStrikes(g, plan, cast, surges, false)
		return
	}
	if repeats := int(g.bonus("SpellEchoes")); repeats > 0 {
		plan.repeats += repeats
	} else if g.proc.take(min(100, g.damage.Stats["EchoChance"])/100) > 0 {
		plan.repeats++
	}
	if g.extraRepeat.take(extraRepeatChance(g)/100) > 0 {
		plan.repeats++
	}
	if g.charge.Kind == "repeat" {
		f.charges.pools[power].paused = true
		defer func() { f.charges.pools[power].paused = false }()
	}
	if g.charge.Kind == "eviscerate" {
		f.charges.pools[frenzy].paused = true
		defer func() { f.charges.pools[frenzy].paused = false }()
	}
	f.repeatStrikes(g, plan, cast/(1+g.support.faster/100), surges, apparition)
}

func (f *fight) afterStrike(g *damageGroup, prior, factor, bleedChance, ignited float64) {
	if g.automatic {
		f.automaticHit(g, prior, bleedChance, ignited)
	} else {
		f.burstFireball(g, factor)
		electricBefore := f.hazards.electric.count
		f.direct(g, prior)
		f.observeGemStates(g, prior, f.hazards.electric.count > electricBefore)
		f.childHits(g, ignited, bleedChance)
		f.grenadeBuffs(g)
	}
}

func (f *fight) consumeFrenzyForStrike(g *damageGroup) {
	if g.basic == nil || f.charges.pools[frenzy].current < 1 {
		return
	}
	if g.basic.throw || g.series.id == sandScourAction {
		g.basic.charged = f.charges.consume(g, frenzy, 1) > 0
	}
}
