package engine

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

type damageGroup struct {
	mushrooms                       *mushroomBed
	gale                            *stormGale
	pactWeights                     map[string]float64
	pactHit                         string
	skillProcs                      remainder
	torrent                         channelHeat
	casterSlot                      int
	blast                           *actorHit
	swarm                           *beetleSwarm
	corpseCredit                    remainder
	vipers                          *viperBites
	shadeBlast                      *childAttack
	triggerSource                   *damageGroup
	companion                       *hireling
	hand                            *handEffects
	grounding                       *childAttack
	resolve                         *deadlyResolve
	dash                            dashState
	world                           *worldcutter
	mountedStun                     float64
	blockHex                        *blockHex
	payload                         *objectPayload
	whisperGain                     float64
	shattering                      *shatteringAttack
	cyclone                         *cycloneRotation
	regulationHits                  native.HitParts
	conductive                      *conductiveRunes
	squireFire                      float64
	commandOrder                    *minionOrder
	explodingIce                    bool
	chargeGifts                     []*chargeGift
	bloodOnHit                      float64
	pack                            *minionPack
	roar                            *bruteRoar
	pet                             *fightingPet
	magic                           spellBonus
	burnHistory                     *burnHistory
	burnDamage                      float64
	sacrament                       *native.BleedSeries
	offering                        *offeringState
	fate                            *minionFate
	events                          []*gemTrigger
	rite                            *gemRite
	mysticMore                      float64
	deaths, deathDamage             float64
	actor                           *actorHit
	sequence                        *actionSeries
	shot                            *boltShot
	rivenBonus                      float64
	cluster                         *childAttack
	voltaicHits, flashHits          remainder
	temporaryFire                   float64
	oilDamage                       float64
	spectral                        *spectralVolley
	ground                          *jaggedSource
	groundBonus                     float64
	barbs                           barbSequences
	bell                            *tempestBell
	timing                          *timedRelease
	kinetic                         *kineticOverload
	packFlicker                     *flickerPack
	gas                             *gasSource
	burst                           *native.PoisonHit
	timedPoison                     bool
	poisonDamage                    float64
	flask                           flaskUse
	basic                           *basicSeries
	children                        []*childAttack
	grantedAttack, wolfMelee        bool
	pillar                          *bladeSource
	bladeCold                       float64
	bladeBeam                       bool
	seals                           *sealBank
	extraParts, exposureParts       native.HitParts
	support                         useEffects
	nextAncestor                    float64
	zenith                          bool
	reserve                         *useStock
	drill                           *perforate
	rageFactor                      float64
	expressionDamage, expressionDPS float64
	surgeDamage, chaosSurgeDamage   float64
	geminiSurgeDamage               float64
	surgeDPS                        float64
	vampiricHits, vampiricWeight    float64
	aftershock                      remainder
	aftershocks                     float64
	extraRepeat                     remainder
	proc                            remainder
	ammoCredit                      float64
	stock                           boltStock
	presence                        *presenceTimeline
	grenade                         *useStock
	detonations                     float64
	conduitWeight, markWeight       float64
	exposureHitBonus                float64
	ignitions                       []native.FireAttempt
	unfinished                      float64
	crystals                        *crystalPlan
	firstHit, lastHit               float64
	pulses                          *pulsePlan
	armour                          armourStrike
	dot                             *dotWindow
	blades                          *bladeSeries
	series                          *attackSeries
	armourLoss, minionSeconds       float64
	minions                         *armourEvents
	waves                           []summonWindow
	summoned                        minionDamage
	stanceBonus, extractedImpale    float64
	detonator                       bool
	link                            *linkedAction
	effects                         chargeEffects
	life, mana                      native.LeechSource
	charge                          clientmeta.ChargeSkill
	variant                         int
	strikes, weight, chargedUses    float64
	special                         *specialAttack

	minion, automatic          bool
	rate, ready, uses, fireSum float64
	index                      int
	id                         string
	damage                     native.SkillDamage
}

func (c *Calculator) evaluate(ctx context.Context, m build.Model, r calculation.Result) (calculation.Result, error) {
	m = c.availableSkills(m, &r)
	m = scenarioModel(m, &r)
	m = prepareOpponent(m, &r)
	m = withSkillQuality(m, &r)
	r, err := c.simulateScenario(ctx, m, r)
	if err == nil {
		defenceWindow(m, &r)
		finishOpponent(m, &r)
	}
	return r, err
}

func (c *Calculator) evaluateRotation(ctx context.Context, m build.Model, r calculation.Result) (calculation.Result, error) {
	r, events, err := c.skillWithEvents(ctx, m, r)
	if err != nil {
		return r, err
	}
	c.prepareChaosSurge(m, &r)
	c.prepareGeminiSurge(m, &r)
	target, valid := damageTarget(m, &r)
	if !valid {
		clientScenarios(m, &r, events, nil)
		return r, nil
	}
	plan := rotationPlan{fight: budget(m, r.Stats)}
	plan.fight.gems.setup(m, r.Stats)
	plan.fight.gemini.setup(m, &r)
	plan.fight.arena.prepare(m, &r, target)
	if n := configured(m, "remnantAllies", 0); n > 0 {
		r.Stats["RemnantAllies"] = n
	}
	plan.fight.openStorm()
	plan.fight.openElements()
	plan.fight.cry.eligible = m.Config["enemyHeavyStunned"].Value == "true" || m.Config["enemyPrimedForStun"].Value == "true"
	plan.fight.cry.power = max(configured(m, "warcryPower", 0), r.Stats["WarcryPower"])
	if err := plan.collectGroups(ctx, c, m, &r, target); err != nil {
		return r, err
	}
	plan.fight.forms.marked = m.Config["enemyMarked"].Value == "true"
	plan.fight.openControl(m)
	plan.fight.weakness.setup(m, &r, plan.groups)
	plan.prepareVortexPath(m, &r)
	plan.checkSpiritSources(&r)
	plan.prepareTempestCopies(m, &r)
	plan.prepareWhispers(m, &r)
	plan.fight.sacrifice = newSacrifice(m, &r)
	plan.fight.prepareMysticism(m, r.Stats)
	plan.fight.remnants = remnantsFrom(r.Stats)
	plan.fight.scrap = scrapFrom(r.Stats)
	plan.bombEstimate(m.MainGroup, &r)
	plan.prepareCold(m, &r)
	plan.windBlades(m, &r, target)
	plan.prepareLinked(m, &r, target)
	plan.fight.frost.applyPresence(r.Stats)
	plan.fight.prepareRecovery(m, &r, plan.groups)
	plan.fight.bloodstone.setup(m, &r)
	plan.fight.openPassives(m, &r, plan.groups)
	openingDisables(m, &r, events)
	plan.fight.expression.setup(m, &r)
	plan.fight.prepareSpecials(m, &r, plan.groups)
	plan.fight.prepareRoar(m, plan.groups)
	plan.fight.startTimeMagic(m, &r, plan.groups)
	plan.prepareGains(m, &r)
	plan.prepareCombatSupports(m, &r)
	plan.prepareAmmo(m, &r)
	plan.setupInstant(&r)
	plan.prepareNight(m, &r)
	plan.prepareBoltEffects(m)
	storms, err := plan.setupStorms(ctx, c, m, &r, target)
	if err != nil {
		return r, err
	}
	if storms != nil {
		plan.prepareChildren(m, &r, true)
		err = storms.simulate(ctx, &r)
		clientScenarios(m, &r, events, nil)
		return r, err
	}
	plan.orderManual(m, &r)
	if err := plan.prepareBreak(ctx, c, m, &r, target); err != nil {
		return r, err
	}
	plan.prepareChildren(m, &r, false)
	plan.prepareRewards(m, &r)
	plan.prepareBells(m, &r)
	plan.fight.preparePoison(m, plan.groups)
	plan.preparePresence(m, &r)
	if len(plan.groups) > 0 {
		clientScenario{m: m, s: r.Stats, mods: r.Modifiers, flags: events}.beforeIncoming()
		plan.fight.startDefence(m, &r)
		plan.fight.setupStandards(c, m, &r)
		plan.preparePets(&r)
		plan.preparePillars(m, &r)
		plan.fight.setupRevival(m, &r, plan.groups)
		plan.fight.setupSwarms(m, plan.groups)
		plan.prepareBarbs(m, &r)
		plan.prepareSalvage(m, &r, target)
		plan.prepareRemnantBuffs(m, &r)
		plan.prepareOrders(m, &r)
		plan.prepareCascades(m, &r)
		plan.prepareGround(&r)
		plan.prepareSpectral(&r)
	}
	plan.fight.checkIncomingEnergy(&r)
	plan.checkStunEnergy(&r)
	plan.calculate(&r)
	plan.fight.reportHerald(r.Stats)
	estimateHeavyStun(m, r.Stats)
	clientScenarios(m, &r, events, plan.groups)
	return r, nil
}

func (plan *rotationPlan) collectGroups(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, target native.Target) error {
	for i, g := range m.Groups {
		if !included(g, i+1 == m.MainGroup) {
			continue
		}
		if err := plan.collect(ctx, c, m, r, target, i+1); err != nil {
			return err
		}
	}
	return nil
}

func (f *fight) openControl(m build.Model) {
	if m.Config["enemyDazed"].Value == "true" {
		f.control.dazedUntil = min(f.seconds, clientmeta.Hazards().DazeSeconds)
		f.control.dazeTime = f.control.dazedUntil
	}
	if m.Config["enemyParried"].Value == "true" {
		f.parriedChance = 1
	}
	f.parry = parryState{melee: m.Config["parriedMelee"].Value == "true", projectile: m.Config["parriedProjectile"].Value == "true"}
}

func estimateHeavyStun(m build.Model, s map[string]float64) {
	rate := s["RotationHeavyStunPerSecond"]
	threshold := configured(m, "enemyHeavyStunThreshold", 0)
	if rate <= 0 || threshold <= 0 {
		return
	}
	if scale := s["EnemyStunThresholdMultiplier"]; scale > 0 {
		threshold *= scale
	}
	s["EstimatedFirstHeavyStunSeconds"] = threshold / rate
}

type rotationPlan struct {
	hexes                   map[string]bool
	fight                   *fight
	groups, manual, summons []*damageGroup
}

func (p *rotationPlan) collect(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, target native.Target, index int) error {
	g := m.Groups[index-1]
	if castsSocketedSpells(g.Gems[0].ID) {
		p.collectCaster(c, m, r, target, index)
		return nil
	}
	if g.Gems[0].ID == ragingSpiritsID {
		return p.collectRagingSpirits(ctx, c, m, r, target, index)
	}
	if r.Stats[fmt.Sprintf("Group%dUmbralSouls", index)] > 0 {
		return nil
	}
	if g.Gems[0].ID == expressionGem {
		return nil
	}
	if chain, ok := utilityAction(g.Gems[0].ID); ok {
		if knownCurse(chain.Root) {
			p.collectHex(m, r, target, index, chain.Root)
		}
		return nil
	}
	if skill := clientmeta.ChargeAction(g.Gems[0].ID); skill.Kind == "freeze" {
		if spiritAvailable(r, index) {
			p.fight.charges.frenzyCooldown = skill.CooldownMS[g.Gems[0].Level] / 1000
			r.Stats["CombatFrenzyCooldown"] = p.fight.charges.frenzyCooldown
		}
		return nil
	}
	if t, ok := clientmeta.Automatic(g.Gems[0].ID); ok {
		return p.collectTrigger(ctx, c, m, r, target, index, &triggerBank{index: index, profile: t})
	}
	return p.collectDamage(ctx, c, m, r, target, index)
}

func (p *rotationPlan) collectTrigger(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, target native.Target, index int, b *triggerBank) error {
	g := m.Groups[index-1]
	if g.ExcludeFromDPS {
		return nil
	}
	if err := c.triggerSpells(ctx, m, r, target, b); err != nil {
		return err
	}
	if b.capacity > 0 && spiritAvailable(r, index) {
		p.fight.banks = append(p.fight.banks, b)
		p.groups = append(p.groups, b.spells...)
	}
	return nil
}

func (p *rotationPlan) collectDamage(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, target native.Target, index int) error {
	g := m.Groups[index-1]
	part, ok, err := c.evaluateGroup(ctx, m, r, target, index)
	if err != nil || !ok || g.ExcludeFromDPS {
		return err
	}
	if isPalmSkill(part.id) {
		p.preparePalm(&part, r)
		return nil
	}
	if part.damage.Stats["FieldLevel"] > 0 {
		p.addField(m, r, &part)
		return nil
	}
	if part.damage.Stats["GrantedEventLevel"] > 0 {
		p.addGranted(m, r, &part)
		return nil
	}
	part.triggerAttempt()
	if part.damage.Stats["SequenceReady"] > 0 {
		return p.planSequence(ctx, c, m, r, &part)
	}
	if _, ok := part.damage.Stats["HeraldHits"]; ok {
		p.groups = append(p.groups, &part)
		return nil
	}
	if part.id == arcticID {
		p.prepareBarrier(m, r, &part)
		if part.automatic {
			p.groups = append(p.groups, &part)
		}
		return nil
	}
	return p.scheduleDamage(ctx, c, m, r, index, part)
}

func (p *rotationPlan) setIndependent(part *damageGroup) {
	if part.damage.Stats["RendingDashHits"] > 0 || part.id == eviscerateID || part.series != nil && part.series.id == elementalSiphonAction {
		p.fight.independent = true
	}
	if part.series != nil && clientmeta.SunderingExplosion(part.series.id) {
		p.fight.gems.track = true
	}
	if (part.basic != nil && part.basic.off.Stats != nil) || part.damage.Stats["NearbyDivineFragments"] > 0 || part.damage.Stats["ShieldFlightSeconds"] > 0 {
		p.fight.independent = true
	}
	if part.damage.Stats["OilDurationMS"] > 0 {
		p.fight.hazards.trackIgnition = true
	}
	if part.damage.Stats["TotemPlacementSeconds"] > 0 || part.reserve != nil || part.grenade != nil || part.drill != nil || part.bonus("SurgeOnCrit")+part.bonus("BoostedOnslaught")+part.bonus("AxeOnslaught")+part.bonus("TotemOnslaughtDelay") > 0 {
		p.fight.independent = true
	}
}

func (p *rotationPlan) scheduleGroup(part *damageGroup, r *calculation.Result, index int) error {
	if part.link != nil && part.automatic {
		switch part.link.hit.ID {
		case releaseToxinsAction:
			p.keepReleaseToxins(r, part)
			return nil
		case trapConduitAction:
			p.keepTrapConduit(r, part)
			return nil
		}
		if p.fight.hazards.darts.skill == nil {
			p.fight.hazards.darts.skill = part
		} else {
			warn(r, "hazard.darts", "Одно срабатывание запускает только одну группу дротиков. Используется первая включённая группа.")
		}
		return nil
	}
	if part.id == stormID || part.id == boltID {
		part.automatic = true
		return nil
	}
	switch {
	case !part.minion:
		p.manual = append(p.manual, part)
	case part.damage.Stats["SummonSeconds"] > 0:
		p.summons = append(p.summons, part)
	case spiritAvailable(r, index):
		part.minionSeconds = p.fight.seconds
		part.rate = 1
	}
	return nil
}

func spiritAvailable(r *calculation.Result, index int) bool {
	if r.Stats["SpiritReservationDeficit"] == 0 {
		return true
	}
	warn(r, fmt.Sprintf("gem.%d.spirit", index), "Общий резерв превышает доступный дух. До устранения дефицита вклад постоянных приспешников и срабатываний в ротацию исключён.")
	return false
}

// Для ручных приоритетов сохраняем порядок списка при равенстве.
// Без приоритета остаётся исходная последовательность связанных действий.
// Номера групп, привязки срабатываний и порядок призыва остаются прежними.
func (p *rotationPlan) orderManual(m build.Model, r *calculation.Result) {
	if len(p.manual) < 2 {
		return
	}
	priority := func(g *damageGroup) int {
		return cmp.Or(m.Groups[g.index-1].RotationPriority, 101)
	}
	slices.SortStableFunc(p.manual, func(a, b *damageGroup) int {
		left, right := priority(a), priority(b)
		if left == right && left != 101 {
			return cmp.Compare(a.index, b.index)
		}
		return cmp.Compare(left, right)
	})
	for i, g := range p.manual {
		r.Stats[fmt.Sprintf("Group%dRotationPosition", g.index)] = float64(i + 1)
	}
}

func (p *rotationPlan) calculate(r *calculation.Result) {
	if len(p.groups) == 0 {
		p.fight.dreamersWrath()
		if p.fight.charges.upkeep.interval > 0 {
			p.fight.charges.advance(p.fight.seconds)
			p.fight.charges.report(r.Stats)
		}
		return
	}
	seconds := cycle(p.manual)
	p.fight.castMinions()
	p.fight.waitForMana = len(p.fight.casters) == 0 && len(p.manual) == 1 && len(p.summons) == 0 && len(p.fight.banks) == 0 && !p.fight.hazards.active && p.manual[0].charge.Kind != "warcry"
	if delay := r.Stats["RotationDisabledSeconds"]; delay > 0 {
		p.fight.until(min(delay, p.fight.seconds))
	}
	p.trackDecay()
	p.fight.dreamersWrath()
	p.fight.run(p.manual, p.summons, seconds)
	if p.fight.steps >= eventLimit {
		warn(r, "rotation", "Превышен предел числа событий. Сократите длительность боя.")
		return
	}
	p.fight.finishVortices()
	p.finishFollowups(r)
	p.fight.finish(p.groups, r)
	p.fight.charges.surge.report(r, p.groups, p.fight.seconds)
	p.fight.charges.chaosSurge.reportChaos(r, p.groups, p.fight.seconds)
	p.fight.gemini.report(r, p.groups, p.fight.seconds)
	p.fight.expression.report(r, p.groups, p.fight.seconds)
	p.finishChildren(r)
	p.finishPillars(r)
	p.fight.triggerStorm(0, false)
	p.reportBoltEffects(r)
	profiles := rotation(p.groups, cycleWithReloads(p.manual, seconds), r)
	p.fight.whispers.series.finish(profiles, r.Stats)
	p.fight.finishLog(r, false, profiles)
	if p.fight.independent {
		delete(r.Stats, "CycleSeconds")
		r.Stats["IndependentCooldowns"] = 1
		assumption(r, "rotation.groups", "Группы проверяются по приоритету, затем в порядке списка. Умения на перезарядке пропускаются до ближайшего доступного применения.")
	}
}

func included(g build.Group, main bool) bool {
	return g.Enabled && len(g.Gems) > 0 && g.Gems[0].Enabled && (main || !g.ExcludeFromDPS)
}

func (c *Calculator) evaluateGroup(ctx context.Context, m build.Model, r *calculation.Result, target native.Target, index int) (damageGroup, bool, error) {
	skill := *r
	if index != m.MainGroup {
		var err error
		skill, err = c.secondary(ctx, m, index)
		if err != nil {
			return damageGroup{}, false, err
		}
		appendSkillIssues(r, skill, index)
	}
	g := damageGroup{index: index, id: m.Groups[index-1].Gems[0].ID, damage: native.SkillDamage{Target: target, Stats: skill.Stats, Mods: skill.Modifiers}}
	if g.id == detonateID {
		return g, skill.Stats["DetonateSeconds"] > 0, nil
	}
	if isPalmSkill(g.id) {
		return g, skill.Stats["AverageDamage"] > 0 && spiritAvailable(r, index), nil
	}
	if skill.Stats["FieldLevel"] > 0 || skill.Stats["SequenceReady"] > 0 || skill.Stats["GrantedEventLevel"] > 0 {
		return g, true, nil
	}
	if hits, ok := skill.Stats["HeraldHits"]; ok {
		g.automatic = true
		g.strikes, g.weight, g.uses = hits, hits, hits
		g.damage.Target.HitsPerUse = 1
		return g, spiritAvailable(r, index), nil
	}
	if limit := skill.Stats["ShardProjectiles"]; limit > 0 {
		target.HitsPerUse = min(limit, target.HitsPerUse)
		g.damage.Target = target
	}
	return c.prepareDamageGroup(m, r, target, index, skill, g)
}

func (c *Calculator) secondary(ctx context.Context, m build.Model, index int) (calculation.Result, error) {
	m.MainGroup = index
	return c.evaluateSkill(ctx, m, calculation.Result{Stats: map[string]float64{}})
}

func appendSkillIssues(r *calculation.Result, skill calculation.Result, index int) {
	prefix := fmt.Sprintf("gem.%d.", index)
	for _, issue := range skill.Issues {
		if strings.HasPrefix(issue.Path, prefix) {
			r.Issues = append(r.Issues, issue)
		}
	}
}

func (g *damageGroup) prepare() bool {
	s := g.damage.Stats
	if kind := clientmeta.OngoingEffect(g.id).Kind; kind != "" {
		g.damage.DotType = strings.ToUpper(kind[:1]) + kind[1:]
	}
	if _, hit := s["HitDPS"]; hit {
		return s["Speed"] > 0
	}
	if _, dot := s["DotDPS"]; !dot || s["CastSeconds"] <= 0 {
		return false
	}
	speed := g.damage.Mods.Resolve("Speed", modifier.Scope{"spell": true}).Apply(1, modifier.Exact)
	s["Speed"] = speed / s["CastSeconds"]
	s["UsesPerSecond"] = s["Speed"]
	if s["Cooldown"] > 0 {
		s["UsesPerSecond"] = min(s["Speed"], 1/s["Cooldown"])
	}
	return s["Speed"] > 0 && (s["BaseCooldown"] == 0 || s["Cooldown"] > 0)
}

// За цикл применяем каждое выбранное умение один раз. Время восстановления
// идёт и во время других действий. Срабатывания не занимают время ручного применения.
func cycle(groups []*damageGroup) float64 {
	var seconds float64
	for _, g := range groups {
		seconds += g.attackTime()
	}
	return rules.Number("cycle_time", seconds, cycleCooldown(groups))
}

func cycleCooldown(groups []*damageGroup) float64 {
	var cooldown float64
	for _, g := range groups {
		if g.link == nil && g.charge.Kind != "warcry" {
			cooldown = max(cooldown, g.damage.Stats["Cooldown"])
		}
	}
	return cooldown
}

type strongest struct {
	index int
	value float64
}

func rotation(groups []*damageGroup, seconds float64, r *calculation.Result) map[combatKey]damageProfile {
	profiles := make(map[combatKey]damageProfile)
	s := r.Stats
	s["CycleSeconds"] = seconds
	assumption(r, "FullDPS", "Оценка на одной цели. Умения применяются по очереди. Учитываются завершённые применения и известные затраты за время боя. Урон состояний и сила событий усредняются.")
	parts, best, common := contributions(groups, s)
	wound := woundEffect(groups, parts, s)
	withered := groups[0].damage.Target.Withered

	common.Shock = groundShock(common.Shock, s)
	ordinary, dot := common.Multipliers(withered)
	witherTaken := common.WitheredTaken(withered)
	added := addedWither(common, withered, s)
	witherTaken += added
	dot += s["JaggedMeanTakenPct"] / 100
	if witherTaken > 0 {
		s["RotationWitheredTakenPct"] = witherTaken
	}
	s["FullHitDPS"], s["FullDotDPS"], s["FullAilmentDPS"] = 0, 0, 0
	for i, g := range groups {
		hit := ordinary + g.groundTaken(s)
		hits := (parts[i].Hits+g.surgeDPS+g.expressionDPS)*hit + parts[i].BreakBonus + parts[i].ChaosHitsOnly*witherTaken/100
		var woundHits float64
		if wound > 0 {
			woundHits = g.meanDamage().PhysicalHits(g.rate) * wound
			hits += woundHits
		}
		if g.expressionDPS > 0 {
			s["ElementalExpressionDPS"] += g.expressionDPS * hit
		}
		if parts[i].BreakBonus > 0 {
			s["FullPhysicalBonusDPS"] += parts[i].BreakBonus
		}
		ongoing := best["dot."+g.id].forGroup(i) * g.dotTaken(s, chaosMultiplier(dot, added, g.damage.DotType))
		bleed, poison, ignite := groupBleed(s, g, best["Bleed"].forGroup(i)), best["Poison"].forGroup(i), best["Ignite"].forGroup(i)
		poison += g.meanPoison(s["RotationSeconds"])
		poison *= chaosMultiplier(dot, added, "Chaos")
		ignite *= chaosMultiplier(dot, added, g.damage.IgniteType())
		ailments := bleed*dot + poison + ignite
		lightning := g.supportOwner().stormfireDamage(ignite, s["RotationSeconds"])
		if lightning > 0 {
			s["StormfireDPS"] += lightning
			ailments += lightning
		}
		bleedBonus := wound + s["SmeltingMeanTakenPct"]/100
		ailments += bleed * bleedBonus
		gas := best["gas"].forGroup(i) * chaosMultiplier(dot, added, "Chaos")
		if g.special != nil {
			ailments += gas
			s["MinionSpecialDPS"] += g.special.extra.hits*hit + gas + g.special.extra.bonus
			s["MinionGasDPS"] += gas
		}
		key := combatKey{g.index, g.id}
		profile := profiles[key]
		profile.totalDPS += hits + ongoing + ailments
		profile.impactDPS += hits
		profile.addHits(g, parts[i], hit, woundHits, parts[i].ChaosHitsOnly*witherTaken/100)
		profile.addEffects(g, ongoing, bleed*(dot+bleedBonus), poison+gas, ignite)
		if lightning > 0 {
			profile.ongoing.Add("Lightning", lightning)
		}
		g.splitExplosion(&profile, profiles, s, hit)
		profiles[key] = profile
		g.reportControl(s, parts[i].Hits*hit+parts[i].BreakBonus+parts[i].ChaosHitsOnly*witherTaken/100)
		g.reportConduit(s, hits)
		s["FullHitDPS"] += hits
		s["FullDotDPS"] += ongoing
		s["FullAilmentDPS"] += ailments
		s[fmt.Sprintf("Group%dImpactDPS", g.index)] += hits
		recordContribution(s, g, hits+ongoing+ailments)
	}
	s["FullHitDPS"] += s["WindBladeDPS"]
	s["FullDPS"] = rules.Number("FullDPS", s["FullHitDPS"], s["FullDotDPS"], s["FullAilmentDPS"])
	return profiles
}

func recordContribution(s map[string]float64, g *damageGroup, dps float64) {
	key := fmt.Sprintf("Group%dDPS", g.index)
	if _, ok := s[key]; !ok {
		s["DPSGroups"]++
	}
	s[key] += dps
	if g.casterSlot > 0 {
		s["FullMinionDPS"] += dps
		s[g.casterKey()+"DPS"] = dps
		return
	}
	if g.minion || g.companion != nil {
		s["FullMinionDPS"] += dps
	}
	if g.actor != nil {
		s[fmt.Sprintf("Group%d%sDPS", g.index, g.id)] += dps
		return
	}
	if g.automatic {
		s["TriggeredDPS"] += dps
		if g.grantedAttack {
			s[fmt.Sprintf("Group%d%sDPS", g.index, g.id)] += dps
		}
	}
}

func (v strongest) forGroup(i int) float64 {
	if i == v.index {
		return v.value
	}
	return 0
}

func (g *damageGroup) meanDamage() native.SkillDamage {
	if g.strikes == 0 {
		return g.damage
	}
	d := g.damage.Scaled((g.weight + g.support.critWeight) / g.strikes)
	if g.support.critUses != 0 || g.support.extraLightning > 0 || g.support.extraHits > 0 {
		d.Stats = maps.Clone(d.Stats)
		d.Stats["CritChance"] += g.support.critUses / g.strikes
		if g.support.extraHits > 0 {
			d.Stats["HitChance"] += 100 * g.support.extraHits / g.strikes / max(1, d.Target.HitsPerUse)
		}
		d.Stats["LightningAverage"] += g.support.extraLightning / g.strikes
		d.Stats["AverageDamage"] += g.support.extraLightning / g.strikes
	}
	if g.vampiricWeight > 0 && g.weight > 0 {
		d = vampiricDamage(d, g.vampiricWeight/g.weight)
	}
	d = g.meanPact(d)
	d = g.support.procs.mean(d, g.strikes)
	d = withChaos(d, g.conduitWeight/g.strikes)
	d = withMark(d, g.markWeight/g.strikes)
	if extra := g.stanceBonus + g.extractedImpale + g.rivenBonus; extra > 0 {
		d.Stats = maps.Clone(d.Stats)
		d.AddFixedPhysical(extra / g.strikes)
	}
	return d
}

func (g *damageGroup) minionContribution(s map[string]float64) native.Contribution {
	if g.pet != nil {
		return g.pet.contribute(g, s)
	}
	if g.swarm != nil {
		return g.swarm.contribution(s["RotationSeconds"])
	}
	p := g.minionPart()
	g.undeadContribution(s, &p)
	if g.damage.Target.Shocked {
		p.Shock = clientmeta.Ailments().ShockPct
	}
	return p
}

func (g *damageGroup) contribution(s map[string]float64) native.Contribution {
	if g.id == "TriggeredFrozenVortexPlayer" {
		return native.Contribution{Dot: g.damage.OngoingDPS()}
	}
	if g.blockHex != nil {
		return native.Contribution{}
	}
	if g.rite != nil {
		return g.riteDamage(s)
	}
	if g.actor != nil {
		part := g.actor.contribution(g.weight, s["RotationSeconds"])
		if g.actor.hound != nil {
			g.actor.hound.contribute(&part, s, g.index)
		}
		if g.id == ragingSpiritsID && len(g.ignitions) > 0 {
			g.applyPulseIgnite(&part, g.spiritFire(), s)
			s["RagingSpiritIgniteDPS"] = part.Ignite
			s["RagingSpiritIgniteAttempts"] = float64(len(g.ignitions))
		}
		return part
	}
	if g.minion {
		return g.minionContribution(s)
	}
	d := g.heatedIgnite(g.meanDamage())
	p := d.Calculate(g.rate, nil)
	if g.series != nil && g.series.finalHits > 0 {
		p.Shock = g.series.tempestShock(g.damage, g.rate, g.strikes)
	}
	g.applyPulseIgnite(&p, d, s)
	g.applyBurnBonus(&p, s)
	g.applyLinkedDamage(&p)
	g.applyArmourToHits(&p, d)
	if g.armour.seconds == 0 && g.regulationHits.Total() != 0 {
		p.Hits += g.regulationHits.Total() / s["RotationSeconds"]
		p.Parts.AddScaled(g.regulationHits, 1/s["RotationSeconds"])
	}
	g.barbs.contribute(&p, s["RotationSeconds"])
	g.addTotemDeaths(&p, s)
	g.applyExplosion(&p, s)
	g.applyBleeding(&p, s)
	if g.dot != nil {
		p.Dot = g.dotDPS(s)
	}
	if g.crystals != nil && g.crystals.ground.seconds > 0 {
		p.Dot = g.damage.OngoingDPS() * g.crystals.ground.seconds / s["RotationSeconds"]
	}
	g.filterAilments(&p, d)
	if g.oilDamage > 0 && s["RotationSeconds"] > 0 {
		p.Ignite = max(p.Ignite, g.oilDamage/s["RotationSeconds"])
	}
	return p
}

func contributions(groups []*damageGroup, s map[string]float64) ([]native.Contribution, map[string]strongest, native.Contribution) {
	parts := make([]native.Contribution, len(groups))
	best := map[string]strongest{}
	var common native.Contribution
	var entrySeconds float64
	for i, g := range groups {
		p := g.contribution(s)
		g.addFateDamage(s, &p)
		g.addReturnDamage(s, &p)
		if g.special != nil && g.special.gasDPS > best["gas"].value {
			best["gas"] = strongest{i, g.special.gasDPS}
		}
		parts[i] = p
		common.Shock = max(common.Shock, p.Shock)
		common.Taken = max(common.Taken, p.Taken)
		common.AddedWither += p.AddedWither
		if p.EntryWither > 0 {
			common.EntryWither = max(common.EntryWither, p.EntryWither)
			entrySeconds = max(entrySeconds, g.damage.Mods.Resolve("EntryWither", nil).Base)
		}
		common.WitherEffect = max(common.WitherEffect, p.WitherEffect)
		for key, value := range map[string]float64{"Bleed": p.Bleed, "Ignite": p.Ignite, "Poison": p.Poison, "dot." + g.id: p.Dot} {
			if value > best[key].value {
				best[key] = strongest{i, value}
			}
		}
	}
	// Истощение при первом входе действует один раз на цель. Ограничиваем
	// число зарядов до усреднения по времени, включая неполный свободный заряд.
	if seconds := s["RotationSeconds"]; entrySeconds > 0 && seconds > entrySeconds {
		free := max(0, clientmeta.Ailments().WitherLimit-common.AddedWither)
		common.EntryWither = min(free, common.EntryWither) * entrySeconds / seconds
	}
	return parts, best, common
}

func (g *damageGroup) reportControl(s map[string]float64, hits float64) {
	if g.minion || hits <= 0 {
		return
	}
	d := g.damage
	melee := g.isMelee()
	projectile := clientmeta.HasTag(g.id, "Projectile")
	rate := g.controlRate(s, fmt.Sprintf("Group%d", g.index), hits, d.HeavyStunWithBonus(hits, melee, projectile, g.mountedStun/max(1, g.strikes)))
	s["RotationHeavyStunPerSecond"] += rate
	s[fmt.Sprintf("Group%dHeavyStunPerSecond", g.index)] += rate
}

func (g *damageGroup) applyBleeding(p *native.Contribution, s map[string]float64) {
	switch {
	case g.sacrament != nil:
		p.Bleed = g.sacrament.Mean(s["RotationSeconds"])
	case g.drill != nil:
		p.Bleed = g.drill.report(s, g.index)
		return
	case g.series != nil && g.series.blood != nil:
		p.Bleed = g.series.blood.Mean(s["RotationSeconds"])
	case g.flask.bleeds != nil:
		p.Bleed = g.flask.bleeds.Mean(s["RotationSeconds"])
	default:
		return
	}
	s[fmt.Sprintf("Group%dBleedDPS", g.index)] = p.Bleed
}

func (g *damageGroup) applyArmourToHits(p *native.Contribution, d native.SkillDamage) {
	// Удары серии проходят проверку брони по отдельности.
	if g.armour.seconds > 0 {
		p.Hits = g.armour.hits / g.armour.seconds
		p.Parts = scaledParts(g.armour.parts, p.Hits)
		p.BreakBonus = g.armour.bonus / g.armour.seconds
	} else if g.blades != nil && g.strikes > 0 {
		p.Hits = g.blades.total * g.rate / g.strikes
		p.Parts = scaledParts(g.blades.parts, p.Hits)
		p.BreakBonus = g.blades.bonus * g.rate / g.strikes
	} else if g.armourLoss > 0 && g.strikes > 0 {
		loss := g.armourLoss * g.rate / g.strikes
		delta := d.PhysicalLoss(g.rate) - loss
		p.Hits += delta
		p.Parts.Add("Physical", delta)
	}
	if g.exposureHitBonus > 0 && g.strikes > 0 && g.armour.seconds == 0 {
		p.Hits += g.exposureHitBonus * g.rate / g.strikes
		p.Parts.AddScaled(g.exposureParts, g.rate/g.strikes)
	}
}

func (g *damageGroup) applyLinkedDamage(p *native.Contribution) {
	if g.link != nil {
		p.Hits = g.link.total / g.link.seconds
		p.Parts = scaledParts(g.link.parts, p.Hits)
		if hasTrapCloud(g.link.hit.ID) {
			p.Poison = g.link.cloud.damage / g.link.seconds
		}
		p.BreakBonus = g.link.breakBonus / g.link.seconds
	}
}

func (g *damageGroup) applyPulseIgnite(p *native.Contribution, d native.SkillDamage, s map[string]float64) {
	if len(g.ignitions) > 0 {
		var active float64
		p.Ignite, active = d.PulseIgnite(g.ignitions, s["RotationSeconds"])
		s[fmt.Sprintf("Group%dIgniteSeconds", g.index)] += active
	}
}

func (g *damageGroup) filterAilments(p *native.Contribution, d native.SkillDamage) {
	if g.timedPoison {
		p.Poison = 0
	}
	if d.Mods.Resolve("WitherHitsOnly", nil).Known {
		p.Bleed, p.Poison, p.Ignite, p.Dot = 0, 0, 0, 0
	}
}

func (p *rotationPlan) scheduleDamage(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, index int, part damageGroup) error {
	if err := c.prepareSpecialBolt(ctx, m, &part); err != nil {
		return err
	}
	if err := c.prepareCluster(ctx, m, &part); err != nil {
		return err
	}
	part.hand = p.prepareHand(m, r, &part)
	part.support.dazzle = part.bonus("ConsumeDaze") > 0
	part.prepareUses()
	part.prepareSeals()
	p.prepareTerrain(m, &part)
	p.planFate(m, r, &part)
	p.setIndependent(&part)
	if part.rite != nil || part.damage.Stats["CoreSeconds"] > 0 {
		p.fight.independent = true
	}
	if part.rite != nil && part.rite.id == agonyAction {
		p.fight.prepareAgony(m, r)
	}
	p.prepareOfferingTarget(r, &part)
	part.prepareSacrifice(r)
	if part.rite != nil && part.rite.id == extraction {
		part.prepareExtraction(m, r)
	}
	c.prepareConductiveRunes(m, r, &part)
	part.prepareDot(m, r)
	part.preparePayload()
	if part.series != nil && part.series.id == "EarthshatterPlayer" {
		p.fight.spikeGroups = append(p.fight.spikeGroups, &part)
	}
	p.groups = append(p.groups, &part)
	return p.scheduleGroup(&part, r, index)
}

func (c *Calculator) prepareDamageGroup(m build.Model, r *calculation.Result, target native.Target, index int, skill calculation.Result, g damageGroup) (damageGroup, bool, error) {
	if _, attack, linked := clientmeta.LinkedAttack(g.id); linked {
		ok := g.prepareLinked(r, m, attack)
		return g, ok, nil
	}
	if g.id == arcticID {
		return g, g.damage.Stats["ArcticStageLimit"] > 0, nil
	}
	g.charge = clientmeta.ChargeAction(g.id)
	if g.id == eviscerateID {
		g.prepareFlickerPack(m, r)
		g.charge.Kind = "eviscerate"
		g.charge.Repeats = g.damage.Stats["EviscerateFlickersPerFrenzy"]
		g.charge.RepeatSpeed = g.damage.Stats["EviscerateSpeedMorePct"]
	}
	g.variant = m.Groups[index-1].Gems[0].StatSet
	if g.charge.Kind == "shock" && target.Shocked && g.variant == 2 {
		warn(r, fmt.Sprintf("gem.%d.charge", index), "Предполагается повторное наложение шока перед каждым вытягивающим ударом.")
	}
	if v, ok := clientmeta.Summon(g.id); ok {
		ok = g.summon(m, r, v)
		return g, ok, nil
	}
	if g.damage.Stats["CompanionGroup"] > 0 {
		g.minion = true
		g.pet = newFightingPet(m, r, &g)
		return g, true, nil
	}
	if g.damage.Stats["BeetleLimit"] > 0 {
		g.minion = true
		return g, true, nil
	}
	if g.prepareRite() {
		if g.rite.id == boneOffering {
			g.blast = minionBlast(m, &g, clientmeta.BoneBlast(), g.rite.level)
		}
		return g, true, nil
	}
	if !g.prepare() {
		return g, false, nil
	}
	g.prepareWorldcutter(m, r)
	g.prepareGrenade()
	g.prepareSeries(m, r)
	g.prepareTiming(m, r)
	g.prepareKineticOverload(m, r)
	g.prepareSpellEvents(m, r)
	g.prepareEffigy()
	warnThreshold(r, skill.Stats, target)
	if index == m.MainGroup && g.kinetic == nil {
		g.damage.Calculate(skill.Stats["UsesPerSecond"], r.Stats)
		g.selectedDPS(r)
	}
	return g, true, nil
}

func (g *damageGroup) applyBurnBonus(p *native.Contribution, s map[string]float64) {
	if g.burnHistory != nil && (g.burnHistory.exclusive || g.burnHistory.timed) && s["RotationSeconds"] > 0 {
		p.Ignite = g.burnDamage / s["RotationSeconds"]
		s[fmt.Sprintf("Group%dAppliedIgniteDPS", g.index)] = p.Ignite
		return
	}
	if g.burnHistory != nil && g.burnHistory.changed && s["RotationSeconds"] > 0 {
		bonus := g.burnDamage / s["RotationSeconds"]
		p.Ignite += bonus
		s[fmt.Sprintf("Group%dBonusIgniteDPS", g.index)] += bonus
	}
}

func (g *damageGroup) applyExplosion(p *native.Contribution, s map[string]float64) {
	if v := g.secondaryExplosion() * g.rate; v > 0 {
		p.Hits += v
		p.Parts.Add("Fire", v)
		s["IgnitedExplosionDPS"] += v
	}
}

func (p *rotationPlan) prepareTerrain(m build.Model, g *damageGroup) {
	switch g.id {
	case galvanicFieldGem:
		p.fight.prepareGalvanic(g)
	case fungalTerrainGem:
		g.prepareMushrooms(m)
	}
}
