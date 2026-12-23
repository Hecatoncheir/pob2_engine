package engine

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

type useStock struct {
	stock int
	next  float64
}

type linkedAction struct {
	parts   native.HitParts
	cloud   cloudTime
	seconds float64
	hit     clientmeta.Action
	useStock
	total, secondary, ice, fire, breakBonus float64
}
type delayedAction struct {
	fragment *clientmeta.Action
	at       float64
	group    *damageGroup
	hit      linkedHit
	weight   float64
}

// Восьмисекундное окно применяется как к урону, так и к восстановлению.
type hazardRegen struct{ base, per float64 }

func regenFor(s map[string]float64, mods modifier.List, pool string) hazardRegen {
	base := s[pool+"RegenPerSecond"]
	inc := mods.Resolve(pool+"RegenRate", nil).Increased
	gain := mods.Resolve("Hazard"+pool+"Regen", nil).Increased
	return hazardRegen{base, base * gain / max(1, 100+inc)}
}

func (f *fight) refreshHazards() {
	h := &f.hazards
	for len(h.history) > 0 && h.history[0] <= f.now-8+1e-9 {
		h.history = h.history[1:]
	}
	n := float64(min(3, len(h.history)))
	f.life.regen = h.life.base + n*h.life.per
	f.mana.regen = h.mana.base + n*h.mana.per
}

func (f *fight) externalFreeze() {
	h := &f.hazards
	count := math.Floor(f.now * h.externalRate)
	if count <= h.externalCount {
		return
	}
	h.externalCount = count
	f.frost.until = count/h.externalRate + clientmeta.Ailments().FreezeSeconds
	f.effectWindow("freeze", count/h.externalRate, f.frost.until, 1)
	h.freezeUses = h.rareUses
}

type hazardState struct {
	detonateDistance            float64
	outOfRange, izaro           bool
	manualDetonate, batchAmbush bool
	batchMore                   float64
	trackIgnition               bool
	exposures                   []burnWindow
	kills                       killEvents
	electric                    shockEvents
	voltaic                     buffWindow
	rareUses                    int
	waitForFire                 bool
	pending                     []placedTrap
	delay, lifetime             float64
	expired                     int
	burns                       []burnWindow
	fireDetonations             float64
	life, mana                  hazardRegen
	externalRate, externalCount float64
	active                      bool
	linkedHit
	ignited, stealth, unique     bool
	secondaryHits, extraAttempts float64
	trapsOnTarget                int
	history                      []float64
	triggered, freezeUses        int
	darts                        dartEvents
	toxins                       *damageGroup
	conduit                      *damageGroup
	toxinsOnBurningGround        bool
	impales                      impaleEvents
	delayed                      []delayedAction
	buff, expires                float64
}

func (p *rotationPlan) hasRearm() bool {
	for _, g := range p.groups {
		if g.link != nil && (g.damage.Stats["RearmChance"] > 0 || g.bonus("StealthRearm") > 0) {
			return true
		}
	}
	return false
}

func newHazards(m build.Model) hazardState {
	enabled := func(key string) bool { return m.Config[key].Value == "true" }
	return hazardState{
		izaro: slices.ContainsFunc(m.Groups, func(g build.Group) bool {
			return included(g, true) && g.Gems[0].ID == "Metadata/Items/Gems/SkillGemIzarosPrototype"
		}),
		detonateDistance: configured(m, "detonateDistance", 0),
		linkedHit: linkedHit{
			frozen:    enabled("enemyFrozen"),
			chilled:   enabled("trapChilled"),
			detonated: enabled("trapDetonate"),
		},
		toxinsOnBurningGround: enabled("toxinsOnBurningGround"),
		delay:                 configured(m, "trapDelay", 0),
		lifetime:              configured(m, "trapLifetime", 0),
		ignited:               enabled("enemyIgnited"),
		stealth:               enabled("trapStealth"),
		unique:                enabled("enemyUnique"),
		secondaryHits:         configured(m, "trapSecondaryHits", 0),
		trapsOnTarget:         int(configured(m, "trapsOnTarget", 1)),
		extraAttempts:         configured(m, "trapRearms", 0),
	}
}

func (g *damageGroup) prepareLinked(r *calculation.Result, m build.Model, hit clientmeta.Action) bool {
	s := g.damage.Stats
	if s["Speed"] <= 0 || s["StoredUses"] <= 0 || s["Cooldown"] <= 0 {
		return false
	}
	g.link = &linkedAction{hit: hit, useStock: useStock{stock: int(s["StoredUses"])}}
	g.automatic = s["HazardTrigger"] > 0
	g.damage.Target.HitsPerUse = 1
	h := newHazards(m)
	h.detonated = h.detonated && !g.automatic
	if s["AlwaysPoison"] > 0 {
		g.damage.Target.Chance = maps.Clone(g.damage.Target.Chance)
		g.damage.Target.Chance["Poison"] = 100
	}
	if s["GasSeconds"] > 0 {
		d := h.hit(g.damage, hit, hit.Parts[1])
		for key, value := range d.Stats {
			s[key] = value
		}
		s["GasPoisonDPS"] = cloudDamage(g, h.linkedHit)
		s["GasExplosionAverage"] = s["AverageDamage"]
		s["HitDPS"] = 0
		s["SuccessfulHitsPerSecond"] = 0
		if m.MainGroup == g.index {
			r.Stats["GasPoisonDPS"] = s["GasPoisonDPS"]
			r.Stats["GasExplosionAverage"] = s["GasExplosionAverage"]
		}
		return true
	}
	d := h.hit(g.damage, hit, hit.Parts[0])
	for key, value := range d.Stats {
		s[key] = value
	}
	s["HitDPS"] = rules.Number("linked_dps", s["AverageDamage"], s["HitChance"], s["UsesPerSecond"])
	s["SuccessfulHitsPerSecond"] = rules.Number("linked_hits", s["HitChance"], s["UsesPerSecond"])
	if m.MainGroup == g.index {
		d.Calculate(s["UsesPerSecond"], r.Stats)
	}
	return true
}

func (a *useStock) refill(now float64, s map[string]float64) {
	for a.stock < int(s["StoredUses"]) && a.next <= now+1e-9 {
		a.stock++
		a.next += s["Cooldown"]
	}
}
func (g *damageGroup) spendUse(f *fight) bool {
	s := g.damage.Stats
	a := g.link
	if !f.stockReady(&a.useStock, s) || !f.pay(g) {
		return false
	}
	f.useOrdnance(&a.useStock, s)
	return true
}
func (a *useStock) take(now float64, s map[string]float64) {
	if a.stock == int(s["StoredUses"]) {
		a.next = now + s["Cooldown"]
	}
	a.stock--
}

func (f *fight) hitState(g *damageGroup) linkedHit {
	h := &f.hazards
	if h.externalRate > 0 {
		f.externalFreeze()
	}
	hit := h.linkedHit
	hit.recent = 0
	hit.opening = h.triggered == 0
	hit.maimed = f.now < h.darts.maimedUntil
	hit.frozen = hit.frozen || f.now+1e-9 < f.frost.until
	hit.ambush = !g.automatic && (h.batchAmbush || h.stealth && !h.manualDetonate && h.triggered < 3)
	hit.detonated = hit.detonated && !g.automatic
	if hit.detonated {
		hit.detonateMore = h.batchMore
	}
	if hit.ambush {
		hit.sequence = float64(h.triggered+1) * g.bonus("AmbushStep")
		pct := g.damage.Mods.Resolve("CarefulPlanning", nil).Increased
		switch h.triggered {
		case 0:
			hit.recent += pct
		case 1:
			hit.buildup = pct
		case 2:
			hit.magnitude = pct
		}
	}
	if hit.ambush {
		hit.buildup += g.damage.Mods.Resolve("AmbushImmobilisation", nil).Increased
	}
	if hit.ambush && h.triggered < 3 && g.damage.Mods.Resolve("StealthLuck", nil).Known {
		hit.lucky = []float64{.11, .33, .66}[h.triggered]
	}
	if h.expires > f.now {
		hit.extraCold = h.buff
	}
	for len(h.history) > 0 && h.history[0] <= f.now-8 {
		h.history = h.history[1:]
	}
	hit.recent += min(50, float64(len(h.history))*g.damage.Mods.Resolve("RecentHazard", nil).Increased)
	return hit
}

// Одно применение оплачивает бросок. События попадания не списывают
// его стоимость ещё раз и не могут рекурсивно бросать другие ловушки.
func (f *fight) activate(g *damageGroup) {
	h := &f.hazards
	hit := f.hitState(g)
	chance := g.damage.Stats["RearmChance"]
	if hit.ambush && h.triggered < 3 && g.damage.Mods.Resolve("StealthRearm", nil).Known {
		chance += []float64{10, 20, 40}[h.triggered]
	}
	// В 1.0.1 повторно взведённая ловушка срабатывает сразу.
	// Для прототипа Изаро необходим отдельный импульс.
	repeats := h.extraAttempts
	if g.damage.Stats["TrapThrow"] > 0 && !h.izaro {
		repeats = max(1, repeats)
	}
	f.triggerTrap(g, hit, 1+chance*repeats/100)
}

func (f *fight) triggerTrap(g *damageGroup, h linkedHit, weight float64) {
	state := &f.hazards
	defer f.releaseTrapConduit(state.conduit)
	f.releaseToxins(state.toxins, h)
	f.record(g, "trap", weight, 0)
	state.triggered++
	f.scrap.drop(f.now, weight)
	state.history = append(state.history, f.now)
	f.refreshHazards()
	if g.damage.Stats["GasSeconds"] > 0 {
		f.createCloud(g, h, weight)
		return
	}
	f.linkedStrike(g, h, 0, weight)
	f.nullTrap(g, weight)
	if g.link.hit.Has("Detonator") {
		f.explodeClouds()
	}
	f.secondaryTraps(g, h, weight)
	state.darts.trigger(f)
}
func (f *fight) secondaryTraps(g *damageGroup, h linkedHit, weight float64) {
	h.opening = false
	for i, p := range g.link.hit.Parts[1:] {
		switch p.ID {
		case "ClusterTrapBombletPlayer":
			f.scheduleCluster(g, h, weight)
		case "FreezingTrapSecondaryPlayer":
			f.scheduleSecondary(g, h, weight)
		case "ConcussiveTrapFrozenExplosionPlayer", "ConcussiveTrapFireProjectilesPlayer":
			f.concussivePart(g, h, i+1, weight)
		}
	}
}

func (f *fight) concussivePart(g *damageGroup, h linkedHit, index int, weight float64) {
	if g.damage.Stats["HitChance"] <= 0 {
		return
	}
	if g.link.hit.Parts[index].ID == "ConcussiveTrapFrozenExplosionPlayer" {
		if h.frozen {
			f.linkedStrike(g, h, index, weight)
			g.link.ice += weight
			f.consumeFreeze()
		}
		return
	}
	if chance := f.hazards.ignition(f.now); chance > 0 {
		f.linkedStrike(g, h, index, weight*chance)
		g.link.fire += weight * chance
	}
}

func (f *fight) consumeFreeze() {
	if f.hazards.frozen || f.now >= f.frost.until {
		return
	}
	if f.hazards.freezeUses > 0 {
		f.hazards.freezeUses--
		return
	}
	f.frost.uptime = max(0, f.frost.uptime-(min(f.seconds, f.frost.until)-f.now))
	f.scavengeShards()
	f.frost.until = f.now
	f.endEffect("freeze")
}

func (f *fight) scheduleSecondary(g *damageGroup, h linkedHit, weight float64) {
	dt := g.link.hit.Parts[0].Stats["freezing_trap_secondary_explosion_interval_ms"] / 1000
	if dt <= 0 {
		return
	}
	n := int(min(f.hazards.secondaryHits, g.damage.Stats["SecondaryCount"]))
	for i := 1; i <= n; i++ {
		at := f.now + float64(i)*dt
		if at > f.seconds+1e-9 {
			break
		}
		f.hazards.delayed = append(f.hazards.delayed, delayedAction{at: at, group: g, hit: h, weight: weight})
	}
	f.sortDelayed()
}

func (f *fight) sortDelayed() {
	slices.SortStableFunc(f.hazards.delayed, func(a, b delayedAction) int {
		if a.at < b.at {
			return -1
		}
		if a.at > b.at {
			return 1
		}
		return 0
	})
}

func (f *fight) processDelayed() {
	for len(f.hazards.delayed) > 0 && f.hazards.delayed[0].at <= f.now+1e-9 && f.steps < eventLimit {
		e := f.hazards.delayed[0]
		f.hazards.delayed = f.hazards.delayed[1:]
		state := f.hitState(e.group)
		state.lucky, state.ambush = e.hit.lucky, e.hit.ambush
		state.detonated, state.detonateMore = e.hit.detonated, e.hit.detonateMore
		state.sequence = e.hit.sequence
		if e.fragment != nil {
			f.strikePart(e.group, state, *e.fragment, 0, e.weight)
			f.hazards.impales.fragments += e.weight
			f.steps++
			continue
		}
		f.linkedStrike(e.group, state, 1, e.weight)
		e.group.link.secondary += e.weight
		f.steps++
	}
}

func (f *fight) linkedStrike(g *damageGroup, h linkedHit, index int, weight float64) {
	f.strikePart(g, h, g.link.hit, index, weight)
}

func (f *fight) strikePart(g *damageGroup, h linkedHit, act clientmeta.Action, index int, weight float64) {
	a := g.link
	h.extraCold = max(h.extraCold, f.gains.cold.at(f.now)) + f.frost.mark.cold(f.now) + f.gems.moon.at(f.now)
	h.extraPhysical = f.gains.physical.at(f.now) + f.gems.inspiration.at(f.now)
	h.extraLightning = f.gains.lightning.at(f.now) + f.gains.thrill.at(f.now) + f.gains.rend.at(f.now)
	h.extraFire = f.gains.fire.at(f.now) + f.gains.angerFont.at(f.now)
	d := f.grantHit(g, h.hit(f.againstArmour(g), act, act.Parts[index]))
	d = f.applyElementalExposure(d)
	d = g.armour.empower(d).Scaled(f.perfection.factor(f.now))
	if weight < 1 {
		// Средний урон вероятностного взрыва не создаёт гарантированное
		// вторичное событие (похищение, заряд или запуск дротика).
		a.addStrike(d, weight)
		f.arenaHit(g, d, 0, 0, weight)
		g.strikes += weight
		g.weight += weight
		return
	}
	if g.support.dazzle && f.now < f.control.dazedUntil {
		f.consumeDaze()
		g.support.guarantee(d)
		d = guaranteedHit(d)
	}
	original := g.damage
	g.damage = d
	if factor := f.morriganFactor(g); factor != 1 {
		d = d.Scaled(factor)
	}
	g.damage = d
	f.consumeGemStates(g)
	g.damage = original
	f.impale(g, &d, act.Parts[index], h)
	f.arenaHit(g, d, 0, 0, weight)
	electricBefore := f.hazards.electric.count
	electricUses := 1 + f.hazards.rareUses + int(d.Mods.Resolve("ExtraElectrocuteUses", nil).Base)
	f.electricHit(g, d, g.damage.Stats["ElectrocuteMultiplier"], electricUses)
	a.addStrike(d, weight)
	ignited := f.burnBeforeHit(g)
	if f.armour != nil {
		f.hitArmour(g, d, weight)
	}
	g.strikes += weight
	g.weight += weight
	g.damage = d
	before := f.frost.count
	prior := f.stack(g)
	f.recordBurn(d, prior)
	f.igniteExposure(d, prior)
	f.drain(g, d)
	f.direct(g, prior)
	f.observeGemStates(g, prior, f.hazards.electric.count > electricBefore)
	f.childHits(g, ignited, 0)
	if f.frost.count > before {
		f.onFreeze(d)
	}
	g.damage = original
}

func (a *linkedAction) addStrike(d native.SkillDamage, weight float64) {
	part := d.Calculate(1, nil)
	a.total += part.Hits * weight
	a.breakBonus += part.BreakBonus * weight
	a.parts.AddScaled(part.Parts, weight)
}

func (f *fight) onFreeze(d native.SkillDamage) {
	state := &f.hazards
	state.freezeUses = state.rareUses + int(d.Mods.Resolve("ExtraFreezeUses", nil).Base)
	if pct := d.Mods.Resolve("BiteCold", nil).Base; pct > 0 {
		state.buff = pct
		ms := d.Mods.Resolve("BiteMS", nil).Base
		if state.unique {
			ms = d.Mods.Resolve("BiteUnique", nil).Apply(ms, modifier.Exact)
		}
		state.expires = f.now + ms/1000
	}
}

func (a *linkedAction) report(s map[string]float64, index int, seconds float64) {
	prefix := fmt.Sprintf("Group%d", index)
	if hasTrapCloud(a.hit.ID) {
		a.cloud.advance(seconds)
		s[prefix+"CloudSeconds"] = a.cloud.seconds
		s[prefix+"GasExplosions"] = a.cloud.explosions
		s[prefix+"CloudDPS"] = a.cloud.damage / seconds
	}
	s[prefix+"SecondaryHits"] = a.secondary
	s[prefix+"FrozenExplosions"] = a.ice
	s[prefix+"FireExplosions"] = a.fire
	s["FrozenExplosions"] += a.ice
	s["FireExplosions"] += a.fire
	s["SecondaryHits"] += a.secondary
	s[prefix+"LinkedHitDPS"] = (a.total + a.breakBonus) / seconds
}

func (p *rotationPlan) prepareLinked(m build.Model, r *calculation.Result, target native.Target) {
	hasFreeze := p.setupHazards()
	p.prepareDetonate(r)
	p.prepareElectric(m, r)
	if !p.fight.hazards.active {
		p.prepareWithoutTraps(m, r)
		return
	}
	p.prepareDetonators(r)
	p.prepareManualTraps()
	h := &p.fight.hazards
	h.darts.prepare(m, r)
	h.kills.prepare(m, r, p.manual)
	if r.Stats["HeartOfIceActive"] > 0 && m.Config["trapChilled"].Value == "" {
		h.chilled = true
		assumption(r, "target.chill", "Пока действует Ледяное сердце, цель считается недавно охлаждённой. Условие можно переопределить.")
	}
	h.life = regenFor(r.Stats, r.Modifiers, "Life")
	h.mana = regenFor(r.Stats, r.Modifiers, "Mana")
	h.externalRate = configured(m, "freezeRate", 0)
	if h.extraAttempts > 0 || p.hasRearm() {
		assumption(r, "rotation.rearm", "При повторном взведении учтён средний урон немедленного срабатывания. Для прототипа Изаро число возможностей задаётся в условиях. Дополнительные состояния и запуски дротиков от повторов не моделируются.")
	}
	if target.HitsPerUse != 1 {
		assumption(r, "config.hitsPerUse", "У ловушек число попаданий определяется отдельными срабатываниями. Общий множитель попаданий не применяется.")
	}
	assumption(r, "rotation.traps", "Оценка для одной цели рядом с ловушкой. Задержка, время жизни и повторная активация задаются в условиях. Без задержки и детонатора ловушка срабатывает после броска.")
	if hasFreeze {
		p.orderFreezingTraps(m, r)
	}
}

func (p *rotationPlan) prepareWithoutTraps(m build.Model, r *calculation.Result) {
	if r.Stats["FuriousRage"] > 0 || m.Config["engulfedKills"].Value == "true" || needsKillEvents(p.manual) || p.fight.chainState.kills || r.Stats["WardRemnantGain"] > 0 || r.Stats["ManaRecoveryOnKill"] > 0 || r.Stats["LifeRemnantGain"] > 0 || r.Stats["LifeOnKillPct"] > 0 || r.Stats["ManaOnCriticalKill"] > 0 || r.Modifiers.Resolve("LifeGainKill", nil).Known || r.Modifiers.Resolve("ManaGainKillPct", nil).Known {
		r.Stats["LifeOnKill"] = math.Floor(r.Stats["Life"] * r.Stats["LifeOnKillPct"] / 100)
		p.fight.hazards.kills.prepare(m, r, p.manual)
	}
	if p.fight.hazards.darts.skill != nil {
		missing(r, "hazard", "Для запуска дротиков включите в итоговый DPS хотя бы одну ловушку.")
	}
	if p.fight.hazards.toxins != nil {
		missing(r, "hazard.toxins", "Для «Высвобождения токсинов» включите в итоговый DPS хотя бы одну ловушку.")
	}
	if p.fight.hazards.conduit != nil {
		missing(r, "hazard.conduit", "Для «Проводника» включите в итоговый DPS хотя бы одну ловушку.")
	}
}

func (p *rotationPlan) setupHazards() bool {
	hasFreeze := false
	for _, g := range p.groups {
		if g.link == nil {
			continue
		}
		g.link.seconds = p.fight.seconds
		if !g.automatic {
			p.fight.hazards.active = true
		}
		if g.damage.Stats["SecondaryCount"] > 0 && g.link.hit.ID == "FreezingTrapPlayer" {
			hasFreeze = true
		}
	}
	return hasFreeze
}

func (p *rotationPlan) orderFreezingTraps(m build.Model, r *calculation.Result) {
	if p.fight.frost.threshold == 0 && m.Config["freezeRate"].Value == "" && !p.fight.hazards.frozen {
		missing(r, "freezeThreshold", "Для накопления заморозки задайте порог цели.")
	}
	first := func(g *damageGroup) bool { return g.link != nil && g.damage.Stats["SecondaryCount"] > 0 }
	slices.SortStableFunc(p.manual, func(a, b *damageGroup) int {
		if first(a) == first(b) {
			return 0
		}
		if first(a) {
			return -1
		}
		return 1
	})
}

func (f *fight) nextUse(groups []*damageGroup) float64 {
	next := f.seconds
	for _, g := range groups {
		next = min(next, f.groupReadyAt(g))
		if next <= f.now {
			return f.now
		}
	}
	if f.hazards.kills.interval > 0 {
		next = min(next, f.hazards.kills.next)
	}
	return f.tempest.boundary(f.scrapBoundary(next))
}

func (f *fight) groupReadyAt(g *damageGroup) float64 {
	if g.id == detonateID {
		return f.detonateReady()
	}
	if f.needsThrownWeapon(g) {
		return max(g.ready, f.thrownUntil)
	}
	if g.charge.Kind == "eviscerate" && !f.readyForEviscerate(g) {
		return f.nextEviscerateCharge(g)
	}
	if !g.shattering.ready(f.bloodstone.current) {
		return f.seconds
	}
	if at := g.cryWait(); at > f.now+timeEpsilon {
		return at
	}
	if !g.support.combat.ready(f.now) || f.requiresCombo(g) {
		return f.seconds
	}
	if until := g.support.combat.until; until > f.now+timeEpsilon {
		return max(until, g.ready)
	}
	if t := g.wakeReaction(); t > f.now+timeEpsilon {
		return min(g.ready, t)
	}
	if f.canBypassArrows(g) {
		return g.sequence.earliest(f)
	}
	if g.sequence != nil && g.sequence.gated {
		return max(g.ready, g.sequence.earliest(f))
	}
	if g.bell != nil {
		return g.bell.nextUse(f.now, g.ready, f.seconds)
	}
	return f.nextGroupUse(g)
}

func (p *rotationPlan) prepareElectric(m build.Model, r *calculation.Result) {
	h := &p.fight.hazards
	if m.Config["enemyRare"].Value == "true" {
		h.rareUses = clientmeta.Hazards().AdditionalUses[0]
	}
	if h.unique {
		h.rareUses = clientmeta.Hazards().AdditionalUses[1]
	}
	if h.active {
		r.Stats["FreezeUses"] = 1 + float64(h.rareUses) + r.Modifiers.Resolve("ExtraFreezeUses", nil).Base
		r.Stats["ElectrocuteUses"] = 1 + float64(h.rareUses) + r.Modifiers.Resolve("ExtraElectrocuteUses", nil).Base
	}
	for _, g := range p.groups {
		if g.bonus("CanOverload") > 0 {
			r.Stats["PrimedElectrocutionPct"] = overloadThresholds[enemyRank(m)]
			assumption(r, "target.overload", "Цель находится рядом. Готовность к электризации проверяется до попадания с учётом редкости противника.")
			break
		}
	}
	for _, g := range p.groups {
		if g.canElectrocute() {
			h.electric.prepare(m, r)
			r.Stats["ElectrocuteUses"] = 1 + float64(h.rareUses) + g.bonus("ExtraElectrocuteUses")
			break
		}
	}
}

func (g *damageGroup) canElectrocute() bool {
	if g.conductive != nil {
		return g.conductive.hit.hit.damage.Stats["ElectrocuteMultiplier"] > 0
	}
	return (g.rite != nil && g.rite.id == voltaicAction) || g.damage.Stats["ElectrocuteMultiplier"]+g.damage.Stats["ElectrocutingRodMS"] > 0
}

func (f *fight) nextGroupUse(g *damageGroup) float64 {
	if g.grenade != nil {
		if f.readyFor(g) {
			return f.now
		}
		return g.grenade.next
	}
	if g.link != nil {
		if f.readyFor(g) {
			return f.now
		}
		return max(f.now, g.link.next)
	}
	if f.independent && f.readyFor(g) {
		return f.now
	}
	return max(g.ready, f.now)
}
