package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Действие занимает время героя, но само по себе не наносит удара.
type gemRite struct {
	afterShieldMS, extraCorpses, shellBonus, demonBonus float64
	id                                                  string
	part                                                clientmeta.Part
	level                                               int
}

func (a gemRite) value(key string) float64 { return a.part.Value(a.level, key) }

func prepareRiteBase(r *calculation.Result, skill build.Gem, source string) bool {
	chains := clientmeta.Actions(skill.ID)
	if len(chains) != 1 {
		return false
	}
	a := chains[0].Root
	if len(a.Parts) == 0 {
		return false
	}
	switch a.ID {
	case agonyAction:
		r.Stats["AgonyFractionPct"] = a.Parts[0].Value(skill.Level, agonyFraction)
		assumption(r, source+".agony", "Ротация дожидается окончания действия на одной цели. Учитываются попадания после защиты. Потеря здоровья показана отдельно от урона. Без запаса здоровья цели рассчитывается только окончание эффекта.")
	case whispersAction:
		whispersStats(r, a, skill, source)
	case meditateAction:
		r.Stats["MeditationMorePct"] = a.Parts[0].Value(skill.Level, meditationSpeed) + a.QualityBonus(skill.Quality, meditationSpeed)
	case manaDrainAction:
		r.Stats["ManaDrainBase"] = a.Parts[0].Value(skill.Level, manaDrainBase) + a.QualityBonus(skill.Quality, manaDrainBase)
	case eclipseAction, refutationAction, selfSacrificeAction, contingencyAction, echoAction, triskelionAction, mantraAction:
	case tempestAction, sealAction, voltaicAction, exchangeAction:
	case riftAction, mirageAction, freezeAction, snapAction, jadeAction:
	case verisiumAction:
		describeVerisium(r, skill, a, source)
	case conductiveRunesAction, stolenRunesAction:
		describeConductiveRunes(r, skill, a, source)
	case demonAction, feast, bloodRage, bloodSacrifice, hollowShell, extraction, soulOffering, painOffering, profaneRitual, "BarragePlayer", "WitherPlayer", "SigilOfPowerPlayer", "SacredGroundPlayer", "SnipersMarkPlayer":
	case beetleSwarmAction:
		describeSwarm(r, skill, a, source)
		return true
	case "BoneOfferingPlayer":
		assumption(r, source+".shield", "Моделируется один защищаемый приспешник. Срок жизни шипа ограничивает действие щита. Для взрыва нужна цель в радиусе.")
	default:
		if _, ok := clientmeta.Order(a.ID); !ok {
			return false
		}
	}
	t := a.Timing(skill.Level)
	if t.Cast <= 0 {
		return false
	}
	r.Stats["RiteLevel"] = float64(skill.Level)
	spellParameters(r, a, skill)
	if a.ID == bloodRage {
		r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
	}
	r.Modifiers.Add("Seconds", modifier.Base, t.Cast, source)
	addCastTime(r, skill.ID, source)
	if cd := a.Cooldown[skill.Level]; cd[1] > 0 && r.Stats["BaseCooldown"] == 0 {
		r.Stats["BaseCooldown"] = float64(cd[1]) / 1000
		r.Modifiers.Add("BaseCooldown", modifier.Base, r.Stats["BaseCooldown"], source)
	}
	assumption(r, source, "В ротации учитываются время применения, стоимость и длительность эффекта. Само усиление не наносит удара.")
	return true
}

func (g *damageGroup) prepareRite() bool {
	s := g.damage.Stats
	if s["RiteLevel"] <= 0 || s["CastSeconds"] <= 0 {
		return false
	}
	a := clientmeta.Actions(g.id)[0].Root
	g.rite = &gemRite{id: a.ID, part: a.Parts[0], level: int(s["RiteLevel"]), afterShieldMS: s["QualityAfterShieldMs"],
		extraCorpses: s["FeastExtraCorpses"], shellBonus: s["ShellGuardBonus"], demonBonus: s["DemonCastSpeedBonus"]}
	element := projectileVortexElement(g.id)
	scope := modifier.Scope{"spell": clientmeta.IsSpell(g.id), "attack": element != "" || s["WeaponObject"] > 0}
	speed := g.damage.Mods.Resolve("Speed", scope).Apply(1, modifier.Exact)
	if a.ID == chariotAction {
		speed = 1
	}
	s["Speed"] = speed / s["CastSeconds"]
	s["UsesPerSecond"] = 1 / max(1/s["Speed"], s["Cooldown"])
	if element != "" {
		g.damage.DotType = element
	}
	return true
}

type gemTimeline struct {
	ice                         *iceArmour
	flames                      []blueFlame
	predator                    predatorState
	inspiration, wolfMaim       buffWindow
	hyenas                      []*fightingPet
	moon                        lunarBlessing
	thefts                      []*gemTrigger
	grounding                   *childAttack
	resolves                    []*deadlyResolve
	raging                      *ragingSpirits
	orders                      orderState
	khatal                      khatalClock
	finishing                   finishingState
	standards                   standardState
	chargeGifts                 []*chargeGift
	night                       darknessState
	gifts                       ritualGifts
	instant                     instantState
	revival                     reviveClock
	elements                    elementalState
	terrain                     battleTerrain
	pillars                     bladeField
	timeMagic                   timeMagic
	magic                       spellEffects
	demon                       demonState
	soak                        formSoak
	guardEffects                guardEffects
	divine                      divineRecovery
	burns                       burnHistory
	igniteDuration              float64
	forge                       forgePower
	mightUntil                  float64
	hasMight                    bool
	powerEffects                combatPower
	wardDrops                   wardDrops
	lines                       leylineState
	feasts                      []feastRecovery
	sacramentEnd, sacramentRate float64
	decay                       decayPool
	offers                      offeringState
	manaReturns                 []manaReturn
	shieldUntil                 float64
	shieldBlockable             bool
	guard                       *activeGuardState
	granted                     []*grantedClock
	tips                        []spearTip
	whirlwind                   *windStorm
	corpses                     int
	mark                        sniperMark
	shield                      boneShield
	targetStates
	stats       map[string]float64
	outside     bool
	barrage     barrageBuff
	power, life sigilState
	wither      timedStacks
}

func (t *gemTimeline) setup(m build.Model, s map[string]float64) {
	t.stats = s
	t.magic.stay = configured(m, "tempestStaySeconds", 300)
	t.magic.overflow = configured(m, "wardOverflowPct", 50)
	t.hasMight = m.Config["unholyMight"].Value == "true"
	t.decay.amount = configured(m, "initialDecay", 0)
	if s["ChayulaDecayPerHit"] > 0 {
		t.decay.killingHit = configured(m, "chayulaKillingHit", 0)
		t.decay.threshold = configured(m, "dreamersWrathAtDecay", 0)
	}
	t.targetStates.setup(m)
	t.corpses = int(configured(m, "nearbyCorpses", 0))
	t.mark.charges = configured(m, "sniperFrenzyCharges", 1)
	t.shield.setup(m)
	t.setupOfferings(m)
	t.shield.available = m.Config["offeringSkeletons"].Value == "" || t.offers.available > 0
	t.setupWardDrops(s)
	t.outside = m.Config["outsideSigil"].Value == "true"
}

func (t *gemTimeline) add(key string, value float64) {
	if t.stats != nil {
		t.stats[key] += value
	}
}

func (f *fight) castRite(g *damageGroup) {
	if g.rite.id == meditateAction {
		f.meditate(g)
		return
	}
	if g.rite.id == extraction {
		f.extractSoul(g)
		return
	}
	if !f.hasRiteResources(g) {
		g.ready = f.riteReady(g.rite.id)
		return
	}
	cast := f.castTime(g)
	if !f.beginStrike(g, cast) {
		return
	}
	end := f.now + cast
	if g.rite.id == chariotAction {
		f.ride(g, end)
	}
	f.until(min(end, f.seconds))
	if f.dead || end > f.seconds+timeEpsilon {
		return
	}
	g.uses++
	if g.rite.id == tameAction {
		f.captureBeast(g)
		return
	}
	if f.issueOrder(g) {
		return
	}
	if f.castMagic(g) || f.castTimeMagic(g) || f.castGift(g) {
		return
	}
	f.applyRite(g)
}

func (f *fight) applyRite(g *damageGroup) {
	switch g.rite.id {
	case agonyAction:
		f.castAgony(g)
	case chariotAction:
		f.finishRide(g)
	case forgeAction, seaAction, snowAction:
		g.useObject(f)
	case whispersAction:
		f.whisper(g)
	case manaDrainAction:
		f.manaDrain(g)
	case "BlazingVortexPlayer", "TornadoShotPlayer":
		f.placeVortex(g)
	case verisiumAction:
		f.generateVerisium(g)
	case conductiveRunesAction, stolenRunesAction:
		f.placeConductiveRunes(g.conductive)
	case demonAction:
		f.enterDemon(g)
	case feast, bloodRage, bloodSacrifice, hollowShell:
		f.useRiteResource(g)
	case soulOffering, painOffering:
		f.placeOffering(g)
	case profaneRitual:
		f.castRitual(g)
	case "SnipersMarkPlayer":
		f.gems.mark.hand = false
		f.gems.mark.until = f.now + g.rite.value("base_skill_effect_duration")/1000
		f.gems.mark.bonus = g.rite.value("enemy_additional_critical_strike_multiplier_against_self") + g.damage.Stats["QualityMarkBonus"]
	case "BoneOfferingPlayer":
		f.placeBone(g)
	case "BarragePlayer":
		f.empowerBarrage(g)
	case "WitherPlayer":
		duration := g.rite.value("active_skill_withered_base_duration_ms") / 1000
		f.gems.wither.apply(f.now, duration, int(clientmeta.Ailments().WitherLimit))
		f.gems.stats["WitherPerStackPct"] = g.rite.value("chaos_damage_taken_+%")
	case "SigilOfPowerPlayer":
		f.gems.power.place(g.rite, f.now, f.gems.stats["Mana"])
	case "SacredGroundPlayer":
		f.gems.life.place(g.rite, f.now, f.gems.stats["Mana"])
	}
}

type sigilState struct {
	rite                                     *gemRite
	until, ready, spent, threshold, interval float64
	stage, limit                             int
}

func (p *sigilState) place(a *gemRite, now, mana float64) {
	*p = sigilState{rite: a, stage: 1, limit: int(a.value("circle_of_power_max_stages")),
		until:     now + a.value("base_skill_effect_duration")/1000,
		threshold: mana * a.value("base_circle_of_power_mana_%_spend_per_upgrade") / 100,
		interval:  a.value("circle_of_power_minimum_time_between_stage_increases_ms") / 1000}
}

func (p *sigilState) active(now float64) bool { return p.rite != nil && now+timeEpsilon < p.until }

func (p *sigilState) spend(now, amount float64) {
	if !p.active(now) || p.stage >= p.limit || p.threshold <= 0 || amount <= 0 {
		return
	}
	p.spent += amount
	if now+timeEpsilon < p.ready || p.spent+timeEpsilon < p.threshold {
		return
	}
	if p.interval > 0 {
		p.stage++
		p.spent = 0
		p.ready = now + p.interval
		return
	}
	n := int(math.Floor((p.spent + timeEpsilon) / p.threshold))
	p.stage = min(p.limit, p.stage+n)
	p.spent -= float64(n) * p.threshold
}

func (p *sigilState) bonus(now float64, key string) float64 {
	if !p.active(now) {
		return 0
	}
	return float64(p.stage) * p.rite.value(key)
}

func (t *gemTimeline) spend(now, amount float64) {
	if t.outside {
		return
	}
	t.power.spend(now, amount)
	t.life.spend(now, amount)
}

func (t *gemTimeline) spellFactor(g *damageGroup, now float64) float64 {
	if t.outside || !t.power.active(now) || g.minion || !clientmeta.IsSpell(g.id) {
		return 1
	}
	return 1 + t.power.bonus(now, "circle_of_power_spell_damage_+%_final_per_stage")/100
}

// Сначала учитываем время жизни старых эффектов, затем освобождаем
// места. Продление на пределе заменяет самый ранний срок окончания.
type timedStacks struct {
	ends       []float64
	last, area float64
	peak       int
}

func (w *timedStacks) advance(now float64) {
	for _, end := range w.ends {
		w.area += max(0, min(now, end)-w.last)
	}
	w.last = now
	w.ends = slices.DeleteFunc(w.ends, func(end float64) bool { return end <= now+timeEpsilon })
}

func (w *timedStacks) apply(now, duration float64, limit int) {
	w.advance(now)
	if duration <= 0 || limit <= 0 {
		return
	}
	if len(w.ends) >= limit {
		w.ends = w.ends[1:]
	}
	w.ends = append(w.ends, now+duration)
	slices.Sort(w.ends)
	w.peak = max(w.peak, len(w.ends))
}

func (t *gemTimeline) finish(seconds float64) {
	t.finishGuardEffects()
	t.burns.advance(seconds)
	if t.stats == nil || seconds <= 0 {
		return
	}
	if t.raging != nil {
		t.raging.report(t.stats, seconds)
	}
	if t.stats["BeamBloodApplied"]+t.stats["CorruptingCryTriggers"]+t.stats["MaliceApplications"]+t.stats["SacramentBloodApplied"] > 0 {
		t.stats["TargetCorruptedBloodLeft"] = t.blood
		t.stats["CorruptedBloodLossPerSecond"] = t.stats["MaliceLifeLoss"] / seconds
	}
	for _, v := range t.pulses {
		t.emit(v, seconds)
	}
	if t.wither.peak > 0 {
		t.wither.advance(seconds)
		t.stats["WitherMeanStacks"] = t.wither.area / seconds
		t.stats["WitherPeakStacks"] = float64(t.wither.peak)
		t.stats["WitherFinalStacks"] = float64(len(t.wither.ends))
	}
	if t.outside {
		return
	}
	if t.power.active(seconds) {
		t.stats["SigilPowerStages"] = float64(t.power.stage)
		t.stats["SigilSpellMorePct"] = t.power.bonus(seconds, "circle_of_power_spell_damage_+%_final_per_stage")
	}
	if t.life.active(seconds) {
		t.stats["SigilLifeStages"] = float64(t.life.stage)
		t.stats["SigilDefenceMorePct"] = t.life.bonus(seconds, "sacred_ground_armour_evasion_energy_shield_+%_final_per_stage")
		for _, key := range []string{"Armour", "Evasion", "EnergyShield"} {
			t.stats["Sigil"+key] = math.Floor(t.stats[key] * (1 + t.stats["SigilDefenceMorePct"]/100))
		}
		t.stats["SigilLifeRegenPerSecond"] = t.life.bonus(seconds, "sacred_ground_life_regeneration_for_allies_per_minute_per_stage") / 60
	}
}

// Самостоятельное умение задаёт свой процент за эффект. Остальные
// источники продолжают использовать общий показатель из таблицы состояний.
func addedWither(c native.Contribution, external float64, s map[string]float64) float64 {
	if external == 0 {
		external = c.EntryWither
	}
	available := max(0, clientmeta.Ailments().WitherLimit-external-c.AddedWither)
	return min(s["WitherMeanStacks"], available) * s["WitherPerStackPct"] * max(0, 1+c.WitherEffect/100)
}

func (t *gemTimeline) regenerate(f *fight, from, to float64) {
	f.finishSoak(to)
	f.oasisFlasks(from, to)
	f.drainDemon(from, to)
	t.divineTick(f, from, to)
	t.decay.advance(t, from, to)
	t.feastTick(f, from, to)
	t.returnMana(f, from, to)
	f.restoreSacrifice(from, to)
	t.offeringRecovery(f, from, to)
	if t.outside || !t.life.active(from) {
		return
	}
	rate := t.life.bonus(from, "sacred_ground_life_regeneration_for_allies_per_minute_per_stage") / 60
	amount := rate * (min(to, t.life.until) - from)
	before := f.life.current
	f.life.restore(amount)
	t.add("SigilLifeRecovered", f.life.current-before)
}

func chaosMultiplier(base, added float64, element string) float64 {
	if element == "Chaos" {
		return base + added/100
	}
	return base
}
