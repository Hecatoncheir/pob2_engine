package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// У здоровья оставляем одну единицу. Восстановление сверх доступного
// максимума пропадает, а зарезервированный ресурс не оплачивает умения.
type poolBudget struct {
	presence   *presenceTimeline
	loss, lost float64
	leechState
	cap, current, regen, spent, recovered float64
}

func (p *poolBudget) restore(amount float64) {
	gain := min(max(0, amount), max(0, p.cap-p.current))
	p.current += gain
	p.recovered += gain
}

func (p *poolBudget) spend(n float64) {
	p.spent += n
	p.current = max(0, p.current-n)
}

type fight struct {
	fieldOrb                               galvanicState
	victims                                pactVictims
	casters                                []*spellCaster
	swarms                                 []*beetleSwarm
	handHexes                              []*blockHex
	weakness                               swordWeakness
	tempest                                *tempestPlacement
	winds                                  *windSeries
	thrownUntil                            float64
	thrownHand                             int
	mounted                                mountedAura
	vortexPath                             vortexPath
	vortices                               []*vortexField
	whispers                               whispersState
	overchannel                            overchannelState
	meditation                             float64
	conductiveLive                         []*conductiveRune
	gems                                   gemTimeline
	shieldMisses                           float64
	rewards                                combatRewards
	conditional                            []*damageGroup
	mystic                                 mysticism
	dyingTotems                            []totemDeath
	air                                    atmosphericMana
	runes                                  runePulses
	forms                                  formState
	chainState                             sequenceState
	oil                                    oilPatch
	bolts                                  boltEffects
	scrap                                  scrapStock
	spectral                               []*damageGroup
	ground                                 jaggedFloor
	bells                                  []*tempestBell
	palmBolts                              palmTrigger
	perfection                             perfectionBuff
	poison                                 *poisonSeries
	poolMisses                             float64
	flasks                                 flaskBudget
	gains                                  combatGains
	control                                combatControl
	cry                                    seismicCry
	coldExposure, lightningExposure        supportExposure
	siphonedResistances                    siphonResistance
	culled, usedInitialFreeze              bool
	poolShieldLoss                         float64
	pulse                                  buffPulse
	meleeHits, lastMovement                float64
	rageReady                              float64
	defence                                *sharedDefence
	dead                                   bool
	passive                                passiveFight
	chargeFlask, chargesSpent, flaskMisses float64
	chaosShieldLoss                        float64
	expression                             expressionState
	rage                                   poolBudget
	rageCost, rageMisses                   float64
	cascade                                slamCascade
	log                                    calculation.CombatLog
	logShield                              *float64
	skipLog                                bool
	recent                                 recentEvents
	vampiricReady                          float64
	apparitions                            float64
	sacrifice                              spellSacrifice
	remnants                               lifeRemnants
	parry                                  parryState
	grenades                               []pendingGrenade
	exposure                               bombWindow
	magazine                               magazine
	gemini                                 geminiSurge
	ammo                                   ammoEvents
	pulses                                 []pulseStream
	armour                                 *armourEvents
	ice                                    barrier
	independent                            bool
	waitForMana                            bool
	stance                                 brokenStance
	walls                                  []wallEvent
	attacks                                []scheduledAttack
	parriedChance                          float64
	spikeGroups                            []*damageGroup
	manaWait                               float64
	hazards                                hazardState
	charges                                chargeSet
	bloodstone                             bloodstoneLances
	hollowBell                             hollowBell
	arena                                  arenaBloodLoss
	agony                                  *agonyState
	resistance                             float64
	specials                               []*specialAttack

	frost                                               frostMeter
	seconds, now, missed, missedTrigger, blocked, steps float64
	mana, life                                          poolBudget
	banks                                               []*triggerBank
	fire                                                []fireEntry
	peak, currentFire                                   float64
}
type fireEntry struct{ expires, amount float64 }

func budget(m build.Model, s map[string]float64) *fight {
	mana := s["ManaUnreserved"]
	life := max(0, s["LifeUnreserved"]-1)
	frost := newFrost(m)
	frost.mark = newFreezingMark(s, configured(m, "freezeRate", 0))
	if p := s["EnemyAilmentThresholdMultiplier"]; p > 0 {
		frost.threshold *= p
	}
	f := &fight{
		air:          atmosphericMana{threshold: s["Mana"] * .35, duration: s["AtmosphericManaSeconds"]},
		lastMovement: -1,
		pulse:        newBuffPulse(s),
		rageCost:     s["RageCost"],
		rage:         poolBudget{cap: s["MaximumRage"], current: s["InitialRage"], regen: s["RageRegenPerSecond"]},
		cascade:      slamCascade{overlap: int(min(3, max(0, configured(m, "cascadeOverlap", 0)))), specified: m.Config["cascadeOverlap"].Value != ""},
		independent:  m.Config["independentCooldowns"].Value == "true",
		hazards:      newHazards(m), frost: frost,
		seconds: configured(m, "rotationSeconds", 10),
		mana:    poolBudget{cap: mana, current: min(mana, configured(m, "initialMana", mana)), regen: s["ManaRegenPerSecond"], loss: s["ManaLossPerSecond"]},
		life:    poolBudget{cap: life, current: min(life, configured(m, "initialLife", life+1)-1), regen: s["LifeRegenPerSecond"]},
	}
	f.prepareRunes(s)
	f.setupLeylines(s)
	f.chainState.capacity, f.chainState.regen, f.chainState.ward = s["MaxRunicWard"], s["RunicWardRegen"], s["MaxRunicWard"]
	return f
}

func (f *fight) advance(now float64) {
	v := &f.remnants
	for len(v.pending) > 0 && v.pending[0] <= now+timeEpsilon {
		f.advanceResources(min(now, v.pending[0]))
		v.pending = v.pending[1:]
		v.restore(f)
	}
	f.advanceResources(now)
	f.accumulateLoss()
}

func (f *fight) advanceResources(now float64) {
	f.charges.advance(now)
	f.chargedGround(now)
	if f.rage.cap > 0 {
		f.rage.refill(f.now, now)
	}
	before := f.mana.current
	f.stormRefill(now)
	f.air.crossing(before, f.mana.current, now)
	f.advanceBuffs(now)
	f.refillFlasks(now)
	f.rechargeDuringAction(now)
	f.leylineTick(f.now, now)
	f.gems.regenerate(f, f.now, now)
	f.gems.elements.decay(f.gems.stats, f.now, now)
	f.advanceDarkness(now)
	f.gems.offeringHits(now)
	f.gems.ice.hits(now)
	f.gems.advanceResolve(now)
	f.passiveAdvance(now)
	f.agony.advance(now)
	f.arena.advance(now)
	f.now = now
	f.gems.khatal.expire(now, f.gems.stats)
	f.gems.khatal.collect(f)
	f.scrap.collect(now)
	f.rewards.infusions.advance(now)
	f.hazards.electric.jolt.advance(now)
}

func (f *fight) pay(g *damageGroup) bool {
	if !f.supportReady(g) {
		return false
	}
	s := g.damage.Stats
	mana, life := f.manaPrice(g), s["LifeCost"]
	free := f.freeAffinitySpell(g)
	if free {
		mana, life = 0, 0
	}
	life += g.support.cry.surcharge(f.now, f.gems.stats["Life"])
	required := g.requiredCharges()
	flaskShort := f.chargeFlask+timeEpsilon < required
	if !f.canPay(mana, life+s["LifeSacrifice"]+f.victims.heroCost(s), flaskShort) || !f.canSpendShield(g) {
		f.record(g, "skip", 0, 0)
		f.missed++
		if g.automatic {
			f.missedTrigger++
		}
		return false
	}
	if !f.spendSequenceWard(s["WardCost"]) {
		return false
	}
	f.overchannel.use(g, f.now)
	f.payExtraShield(g)
	f.spendRage(g, s)
	g.zenith = g.bonus("ZenithDamage") > 0 && f.mana.current > 0.9*s["Mana"]
	beforeMana := f.mana.current
	f.payMana(g, mana)
	f.paidGemEvents(g, beforeMana, mana)
	f.manaSurge(g, mana)
	f.paidAffinity(g, mana, free)
	f.passive.action(g, f.now, mana)
	f.life.spend(life)
	g.support.cry.pay(f.now, life)
	f.fromLifeCost(g, life)
	f.paidSupport(g)
	f.sacrificePact(g)
	g.support.slam.pay(f, mana+life)
	f.spendFlasks(g, required)
	f.spendForBreak(g)
	if pct := g.bonus("ChaosLoss"); pct > 0 {
		if g.bonus("LockLife") == 0 {
			f.life.spend(min(f.life.current, s["Life"]*pct/100))
		}
		f.chaosShieldLoss += s["EnergyShield"] * pct / 100
	}
	f.warcryRecovery(g, s)
	f.record(g, "use", 0, 0)
	return true
}

func (f *fight) warcryRecovery(g *damageGroup, s map[string]float64) {
	if g.charge.Kind == "warcry" {
		pct := g.bonus("WarcryRecovery") / 100
		if g.bonus("VaalPact")+g.bonus("LockLife") == 0 {
			f.life.restore(s["Life"] * pct)
		}
		f.mana.restore(s["Mana"] * pct)
	}
}

func (f *fight) report(s map[string]float64) {
	f.gems.finish(f.seconds)
	f.gems.reportCorpses(s)
	s["RotationSeconds"] = f.seconds
	f.pulse.report(s)
	f.bloodstone.report(s)
	f.hollowBell.report(s)
	f.arena.report(s, f.seconds)
	f.agony.report(s, f.seconds)
	f.flasks.report(s)
	f.finishPoison(s)
	f.ground.report(s, f.seconds)
	if f.pulse.loss > 0 {
		s["BerserkLifeLost"] = f.life.lost
	}
	if f.chargesSpent > 0 || f.flaskMisses > 0 {
		s["ManaFlaskChargesSpent"] = f.chargesSpent
		s["ManaFlaskChargesRemaining"] = f.chargeFlask
		s["ManaFlaskChargeMisses"] = f.flaskMisses
	}
	if f.chaosShieldLoss > 0 {
		s["ChaosSkillShieldLoss"] = f.chaosShieldLoss
	}
	if f.rage.cap > 0 {
		s["RotationRageSpent"], s["RotationRageRestored"] = f.rage.spent, f.rage.recovered
		s["RotationRageRemaining"], s["RageResourceMisses"] = f.rage.current, f.rageMisses
	}
	if f.life.overflow > 0 {
		s["RotationLifeOverflow"] = max(0, f.life.current-f.life.cap)
	}
	if f.life.lost > 0 {
		s["RotationLifeLost"] = f.life.lost
	}
	if f.mana.loss > 0 || f.mana.lost > 0 {
		s["RotationManaLost"] = f.mana.lost
	}
	if f.apparitions > 0 {
		s["AbyssalApparitions"] = f.apparitions
	}
	f.charges.report(s)
	f.life.reportLeech(s, "Life", f.seconds)
	f.mana.reportLeech(s, "Mana", f.seconds)
	s["RotationManaSpent"], s["RotationLifeSpent"] = f.mana.spent, f.life.spent
	s["RotationManaPerSecond"], s["RotationLifePerSecond"] = f.mana.spent/f.seconds, f.life.spent/f.seconds
	s["RotationManaRestored"], s["RotationLifeRestored"] = f.mana.recovered, f.life.recovered
	s["RotationManaRemaining"], s["RotationLifeRemaining"] = f.mana.current, min(s["LifeUnreserved"], f.life.current+1)
	s["ResourceMisses"], s["TriggerResourceMisses"] = f.missed, f.missedTrigger
	s["RotationFlammabilityPct"] = min(100, f.peak)
	if f.ice.group != nil {
		s["ArcticStages"] = f.ice.stages
		s["ArcticExplosions"] = f.ice.group.uses
	}
	if f.manaWait > 0 {
		s["ManaWaitSeconds"] = f.manaWait
	}
	f.sacrifice.report(s)
	f.hazards.report(s)
	f.scrap.report(s)
	f.cry.report(s)
	f.control.report(s)
	f.gains.report(s)
	f.air.report(s)
	f.reportMysticism(s)
	f.runes.report(s)
	f.rewards.report(s)
	f.oil.report(s, f.seconds)
	if f.gains.opened {
		s["CriticalWeaknessAfterOpening"] = f.passive.effects.weakness
	}
	f.remnants.report(s, f.life.current+1)
	if f.parry.uses > 0 {
		s["ParryAttacks"] = f.parry.uses
	}
	f.frost.report(s, f.seconds)
	for _, b := range f.banks {
		if b.cost > 0 {
			s["InvocationEnergyCost"] += b.cost
			s["Invocations"] += b.invocations
		}
		s["TriggerEnergyGained"] += b.generated
		s["TriggerEnergyRemaining"] += b.energy
		s["TriggerActivations"] += b.fired
		s["TriggerEnergyCapacity"] += b.capacity
	}
}

func (f *fight) nextStep(next float64) float64 {
	limit := f.gems.grantedBoundary(f.nextPulse(f.defenceBoundary(next)))
	if when := f.passive.nextRegenPulse; when > f.now {
		limit = min(limit, when)
	}
	limit = f.stormBoundary(limit)
	limit = f.gems.night.boundary(limit)
	limit = f.gems.standards.feast.boundary(limit)
	limit = f.gems.khatal.boundary(limit)
	limit = f.gems.timeMagic.boundary(limit)
	limit = f.gems.revival.boundary(limit)
	limit = f.swarmBoundary(limit)
	limit = f.gems.pillars.boundary(limit)
	limit = f.gems.terrain.boundary(limit)
	if p := &f.gems.powerEffects; p.amount > 0 {
		limit = min(limit, p.detonate)
	}
	if q := f.gems.wardDrops.queue; len(q) > 0 {
		limit = min(limit, q[0])
	}
	limit = f.gems.offers.boundary(limit)
	limit = f.gems.lines.boundary(f, limit)
	limit = f.grenadeBoundary(limit)
	limit = f.hazards.trapBoundary(limit)
	limit = f.attackBoundary(limit)
	if f.runes.interval > 0 {
		limit = min(limit, f.runes.next)
	}
	for _, death := range f.dyingTotems {
		limit = min(limit, death.at)
	}
	limit = f.chainBoundary(limit)
	limit = f.spectralBoundary(limit)
	if v := f.gems.raging; v != nil && v.meta.next > f.now {
		limit = min(limit, v.meta.next)
	}
	if f.vortexPath.next > f.now {
		limit = min(limit, f.vortexPath.next)
	}
	limit = f.tempest.boundary(limit)
	limit = f.ice.boundary(limit)
	limit = f.hazards.boundary(limit)
	limit = f.casterBoundary(limit)
	dt := limit - f.now
	for _, b := range f.banks {
		dt = b.boundary(f.now, dt)
	}
	return dt
}

func (f *fight) attackBoundary(limit float64) float64 {
	if len(f.hazards.delayed) > 0 {
		limit = min(limit, f.hazards.delayed[0].at)
	}
	if len(f.hazards.history) > 0 {
		limit = min(limit, f.hazards.history[0]+8)
	}
	if len(f.walls) > 0 {
		limit = min(limit, f.walls[0].at)
	}
	if len(f.attacks) > 0 {
		limit = min(limit, f.attacks[0].at)
	}
	if v := f.winds; v != nil && v.next < v.count {
		limit = min(limit, v.at())
	}
	if w := &f.rewards.wind; len(w.damage) > 0 {
		limit = min(limit, w.expires)
	}
	return limit
}

// Между попаданиями энергия и ресурсы прибывают непрерывно.
// После каждого срабатывания заново учитываем остаток и возврат энергии.
func (f *fight) until(next float64) {
	for !f.dead && f.now < next && f.steps < eventLimit {
		dt := f.nextStep(next)
		f.advance(min(next, f.now+dt))
		f.receiveDefence()
		f.snapshotRift()
		f.collectFury()
		f.activatePinnacle()
		f.reviveStep()
		f.advanceSwarms()
		f.detonateVolatility()
		f.chainEvents()
		if f.dead {
			return
		}
		f.rechargeTriggers(dt)
		f.explodeTotems()
		f.rewards.wind.release(f)
		f.addDiskWinds()
		f.tempest.tick(f)
		f.healAllies()
		f.hazards.kills.process(f)
		f.consumeElectric()
		if f.hazards.active {
			f.refreshHazards()
		}
		f.ice.tick(f)
		f.expireWalls()
		f.collectWardDrops()
		f.tickOfferings()
		f.gems.pillars.pulse(f)
		f.tickLances(false)
		f.grantedEvents()
		f.releaseAttacks(false)
		f.launchSpectral()
		f.externalVortexShot()
		f.metaSpirits()
		f.castMinions()
		f.checkTraps(false)
		f.processDelayed()
		f.processPulses()
		f.explodeGrenades(false)
		f.steps++
		if f.kineticInterrupted() || f.meditationInterrupted() {
			return
		}
	}
}

func (f *fight) rechargeTriggers(dt float64) {
	for _, b := range f.banks {
		if b.blockInterval > 0 && f.now+timeEpsilon >= b.nextBlock {
			b.nextBlock += b.blockInterval
			f.charge(b, b.profile.Block)
		}
		if b.external > 0 || b.nextInvocation > 0 || b.cost > 0 {
			f.charge(b, b.external*dt)
		}
	}
}

func (f *fight) canPay(mana, life float64, flaskShort bool) bool {
	short := f.mana.current+1e-9 < mana || f.life.current+1e-9 < life
	rageShort := f.rage.current+1e-9 < f.rageCost
	if rageShort {
		f.rageMisses++
	}
	if flaskShort {
		f.flaskMisses++
	}
	if short {
		f.poolMisses++
	}
	return !short && !rageShort && !flaskShort
}

func (f *fight) spendRage(g *damageGroup, s map[string]float64) {
	if f.rageCost > 0 || f.passive.rage && g.damage.Stats["AttackDamagePct"] > 0 {
		// Урон атаки рассчитан при начальной ярости. Для этого применения
		// заменяем её текущей величиной до оплаты, не начисляя бонус дважды.
		scale := g.damage.Mods.Resolve("RageEffect", nil).Apply(1, modifier.Exact)
		if g.bonus("RageKeystone") > 0 {
			scale = 0
		}
		g.rageFactor = (100 + math.Floor(f.rage.current)*scale) / (100 + math.Floor(s["InitialRage"])*scale)
		f.rage.spend(f.rageCost)
	}
}
