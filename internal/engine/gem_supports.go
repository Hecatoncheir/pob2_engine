package engine

import (
	"cmp"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	flareTwo     = "SupportManaFlareTwoPlayer"
	discharge    = "SupportElementalDischargePlayer"
	staticShocks = "SupportStaticShocksPlayer"
	currentChain = "SupportDeadlyCurrentPlayer"
	malice       = "SupportSevirasMalicePlayer"
)

func (g *damageGroup) triggerLevel(base int) int {
	s := g.damage.Stats
	return cmp.Or(int(s["LinkedLevel"]), int(s["EffectiveGemLevel"]), int(s["ChainLevel"]), base)
}

type gemTrigger struct {
	hitEventState
	linked *gemCascade
	id     string
	part   clientmeta.Part
	level  int
	pulse  pulseSource
	hit    *childAttack
	extra  [3]*childAttack
	credit remainder
}

func (a supportAction) eventSlot(gems []build.Gem, slot int) bool {
	id := gems[slot].ID
	chains := clientmeta.Actions(id)
	if len(chains) != 1 || chains[0].Unused || len(chains[0].Root.Parts) != 1 {
		return false
	}
	switch chains[0].Root.ID {
	case soleraiSupport:
		flat("CannotIgnite")(a, 1)
	case viperSupport, shadeSupport:
		flat("OriginSlot")(a, float64(slot))
		return true
	case "SupportKnockbackWavePlayer":
		return a.windWave(chains[0])
	case battershout:
		flat("BreakCry")(a, 1)
	case staticShocks:
		if usesStormTimeline(a.m, gems) {
			return false
		}
	case discharge:
		for _, key := range []string{"CannotIgnite", "CannotFreeze", "CannotShock"} {
			flat(key)(a, 1)
		}
		metric("CannotFreeze")(a, 1)
	case malice:
		metric("CannotFreeze")(a, 1)
		flat("CannotFreeze")(a, 1)
	case crystals:
		flat("CannotBleed")(a, 1)
	case einhar:
		a.restrictEinhar()
	case flareTwo, currentChain, stormfire, beheadOne, behead, tempo, nova, deadlyResolveID, groundingRodID:
	default:
		if !a.linkedSlot(chains[0].Root.ID) {
			return false
		}
	}
	flat("GemEventSlot")(a, float64(slot))
	return true
}

// В ротации сфер импульсами уже управляет общий план чар молнии.
func usesStormTimeline(m build.Model, gems []build.Gem) bool {
	for _, gem := range gems {
		if gem.Enabled && strings.Contains(gem.ID, "SupportGemLivingLightning") {
			return true
		}
	}
	return hasGroup(m, orbID) || hasGroup(m, rainID) || hasGroup(m, stormID)
}

// Резервирование само по себе не наносит урон. У таких камней
// вариант поддержки определяет связанное попадание из таблицы GGG.
func supportUsesAttack(id string) bool {
	if clientmeta.HasTag(id, "Attack") {
		return true
	}
	chains := clientmeta.Actions(id)
	if len(chains) != 1 || chains[0].Root.Has("Hit") {
		return false
	}
	for _, a := range chains[0].Linked {
		if a.Has("Hit") && (a.Kind == "attack" || a.Kind == "spell") {
			return a.Kind == "attack"
		}
	}
	return false
}

func linkedEventAction(c clientmeta.Chain, attack bool) (clientmeta.Action, bool) {
	for _, a := range c.Linked {
		if len(a.Parts) == 0 {
			continue
		}
		if len(c.Linked) == 1 || attack == (a.Kind == "attack") {
			return a, true
		}
	}
	return clientmeta.Action{}, false
}

func (p *rotationPlan) prepareGemEvent(m build.Model, r *calculation.Result, g *damageGroup, mod modifier.Modifier, storms bool) {
	if storms || g.minion || g.automatic {
		warn(r, mod.Source, "Это срабатывание поддерживается только в обычной ротации самостоятельно применяемых умений.")
		return
	}
	gems := m.Groups[g.index-1].Gems
	support := gems[int(mod.Value)]
	c := clientmeta.Actions(support.ID)[0]
	v := &gemTrigger{id: c.Root.ID, part: c.Root.Parts[0], level: support.Level}
	switch v.id {
	case soleraiSupport:
		p.fight.prepareSun(m, r, g, c, mod.Source)
		return
	case groundingRodID, deadlyResolveID:
		level := g.triggerLevel(gems[0].Level)
		p.fight.prepareReaction(m, r, g, c, level, mod.Source)
		return
	case malice, stormfire, beheadOne, behead, einhar, tempo:
	default:
		a, ok := linkedEventAction(c, supportUsesAttack(g.id))
		level := g.triggerLevel(gems[0].Level)
		if !ok || !v.prepareHit(g, a, level) {
			if g.companion != nil && needsFlatDamage(a, level) {
				missing(r, mod.Source, "У срабатывания нет собственной базы урона. Укажите добавленный урон молнией или огнём к атакам компаньона.")
			} else {
				warn(r, mod.Source, triggerFailure(a, level))
			}
			return
		}
	}
	p.fight.gems.track = true
	g.events = append(g.events, v)
	v.describe(r, mod.Source)
	v.prepareCombat(m, r, mod.Source)
	if v.linked != nil {
		v.setupLanding(m, r, mod.Source)
	}
}

func needsFlatDamage(a clientmeta.Action, level int) bool {
	return a.Has("NonWeaponAttack") && len(a.Parts) > 0 && a.Parts[0].Damage[level] > 0 && a.Parts[0].Has("replace_main_hand_unarmed_attack_stats_with_nothing_type")
}
func triggerFailure(a clientmeta.Action, level int) string {
	if needsFlatDamage(a, level) {
		return "Для отдельной атаки поддержки в данных клиента нет базового диапазона урона. Проверьте добавленный урон к атакам на экипировке."
	}
	return "В данных GGG нет параметров срабатывания этого уровня."
}

func (v *gemTrigger) describe(r *calculation.Result, source string) {
	switch v.id {
	case flareTwo:
		assumption(r, source, "Взрыв проверяет полную ману до оплаты и расходует долю остатка после неё. За единицу израсходованной маны принят один базовый урон огнём.")
	case discharge:
		assumption(r, source, "Разряд расходует состояния до текущего попадания. Одно срабатывание имеет общую перезарядку для всех трёх стихий. Средний урон поджога в сводке не обрывается при расходовании.")
	case currentChain, staticShocks:
		assumption(r, source, "Считаются новые шоки и электризации от этого умения. Удары по соседним целям показаны отдельно от урона по основной цели.")
	case malice:
		assumption(r, source, "Осквернённая кровь расходуется последующими попаданиями других умений. Потеря здоровья цели учитывается отдельно от урона удара. Ограничение запаса действует при заданном здоровье противника.")
	}
}

func triggeredPart(g *damageGroup, a clientmeta.Action, level int, element string, base float64) *childAttack {
	kind := a.Kind
	if kind == "action" {
		kind = "secondary"
	}
	d := triggeredDamage(g.damage, a.Parts[0], level, base, element, kind)
	if a.Kind == "attack" && element == "Lightning" {
		d = childDamage(g.damage, a, level, false)
	}
	return &childAttack{hit: &damageGroup{index: g.index, id: a.ID, damage: d, automatic: true, grantedAttack: true}}
}

func (v *gemTrigger) prepareHit(g *damageGroup, a clientmeta.Action, level int) bool {
	switch v.id {
	case battershout:
		return v.startBattershout(g, a, level)
	case crystals, nova:
		return v.startCombatHit(g, a, level)
	case flareTwo, discharge, currentChain, staticShocks:
	default:
		return v.startLinkedHit(g, a, level)
	}
	if a.Cooldown[level][1] == 0 && len(a.Cooldown) == 1 {
		level = 1
	}
	v.part, v.level = a.Parts[0], level
	if !v.matchHit(g, a, level) {
		return false
	}
	if a.Cooldown[level][1] <= 0 || !v.hit.prepareCooldown(a, level) {
		return false
	}
	switch v.id {
	case flareTwo:
		g.children = append(g.children, v.hit)
	case discharge:
		g.children = append(g.children, v.extra[:]...)
	}
	return true
}

func (v *gemTrigger) matchHit(g *damageGroup, a clientmeta.Action, level int) bool {
	switch v.id {
	case flareTwo:
		v.hit = triggeredPart(g, a, level, "Fire", 1)
		v.hit.manaPct = v.value("support_mana_flare_%_of_current_mana_consumed") / 100
		return v.hit.manaPct > 0
	case discharge:
		return v.elementHits(g, a, level)
	default:
		v.hit = triggeredPart(g, a, level, "Lightning", v.average("Lightning"))
		return v.hit.hit.damage.Stats["AverageDamage"] > 0
	}
}

func (v *gemTrigger) elementHits(g *damageGroup, a clientmeta.Action, level int) bool {
	for i, name := range []string{"Fire", "Cold", "Lightning"} {
		base := v.average(name)
		if base <= 0 {
			return false
		}
		v.extra[i] = triggeredPart(g, a, level, name, base)
		v.extra[i].hit.id += name
	}
	v.hit = v.extra[0]
	return true
}

func (v *gemTrigger) value(key string) float64 { return v.part.Value(v.level, key) }

func (v *gemTrigger) average(element string) float64 {
	if v.value("main_hand_weapon_maximum_lightning_damage") > 0 {
		return (v.value("main_hand_weapon_minimum_lightning_damage") + v.value("main_hand_weapon_maximum_lightning_damage")) / 2
	}
	k := strings.ToLower(element) + "_damage"
	return (v.value("spell_minimum_base_"+k) + v.value("spell_maximum_base_"+k)) / 2
}

func (v *gemTrigger) ready(now float64) bool {
	s := v.hit.hit.damage.Stats
	v.hit.stock.refill(now, s)
	if v.hit.stock.stock <= 0 {
		return false
	}
	v.hit.stock.take(now, s)
	return true
}

func (v *gemTrigger) manaFlare(f *fight, g *damageGroup, before, cost float64) {
	if g.minion || cost <= 0 || before < cost || before != g.damage.Stats["Mana"] || f.mana.current >= before || !v.ready(f.now) {
		return
	}
	balance := f.mana.current
	amount := balance * v.hit.manaPct
	f.mana.current -= amount
	f.mana.lost += amount
	f.air.crossing(balance, f.mana.current, f.now)
	v.hit.manaConsumed += amount
	v.hit.casts++
	f.extraStrike(v.hit.hit, amount)
}

func (f *fight) paidGemEvents(g *damageGroup, before, cost float64) {
	f.gems.spend(f.now, cost)
	f.terrainCharges(g)
	f.spellPaid(g, before, cost)
	f.darkAmbush(g)
	f.useChargeGifts(g)
	for _, v := range g.events {
		v.payEvent(f)
		if v.id == flareTwo {
			v.manaFlare(f, g, before, cost)
		}
	}
}

// Состояния одного противника общие для всех умений. Источник нового
// шока важен для цепи и импульсов, уже имеющийся шок их не запускает.
type targetStates struct {
	consumableStates
	blood, bloodCap         float64
	track, initialFreeze    bool
	igniteUntil, shockUntil float64
	ignites, shocks         remainder
	nearby, wet             int
	pulses                  []*gemTrigger
}

func (t *targetStates) setup(m build.Model) {
	t.shocked = int(configured(m, "shockedForRift", 0))
	t.electrocuted = int(configured(m, "electrocutedForRift", 0))
	t.bloodCap = configured(m, "enemyMaxLife", 0) / 2
	if m.Config["enemyIgnited"].Value == "true" {
		t.igniteUntil = math.Inf(1)
		if remaining := configured(m, "igniteRemainingSeconds", 0); remaining > 0 {
			t.igniteUntil = remaining
			t.igniteDPS = configured(m, "enemyIgniteDPS", 0)
		}
	}
	if m.Config["enemyShocked"].Value == "true" {
		t.shockUntil = math.Inf(1)
	}
	t.initialFreeze = m.Config["enemyFrozen"].Value == "true"
	t.nearby = int(configured(m, "nearbyEnemies", 0))
	t.wet = int(configured(m, "nearbyDrenchedEnemies", 0))
}

func (f *fight) consumeGemStates(g *damageGroup) {
	f.groundingBeam(g)
	if g.bloodOnHit > 0 {
		f.applyBloodBeam(g)
	} else if f.gems.blood > 0 {
		f.spendCorruptedBlood(g)
	}
	for _, v := range g.triggerGroup().events {
		switch v.id {
		case beheadOne, behead, einhar:
			v.startStealing(f, g)
		case soleraiSupport:
			f.consumeForSun(g, v)
		case riftTrigger, pillarTrigger:
			f.consumeNearby(g, v)
		case nova, crystals:
			f.triggerBlood(v, g)
		case discharge, malice:
			if v.credit.take(g.damage.ExpectedHits()) >= 1 {
				f.useAilments(v, g.damage.DamageOnHit())
			}
		}
	}
}

func (f *fight) consumeNearby(g *damageGroup, v *gemTrigger) {
	if v.credit.take(g.damage.ExpectedHits()) < 1 {
		return
	}
	if v.id == riftTrigger {
		f.createRift(v)
	} else {
		f.createPillar(v)
	}
}

func (f *fight) useAilments(v *gemTrigger, damage float64) {
	present := f.ailmentsToConsume()
	if v.id == discharge {
		f.dischargeElements(v, present)
		return
	}
	if !present[consumableFreeze] {
		return
	}
	f.takeGemFreeze()
	f.gems.add("MaliceApplications", 1)
	amount := damage * v.value("consume_freeze_on_hit_to_inflict_corrupted_blood_%_damage_dealt") / 100
	t := &f.gems
	t.add("MaliceBaseDamage", amount)
	t.blood += amount
	if t.bloodCap > 0 {
		t.blood = min(t.blood, t.bloodCap)
	}
}

// Свойство hits_cannot_consume_corrupted_blood действует только на
// усиленные удары. Потеря здоровья от расхода не создаёт ещё одно попадание.
func (f *fight) spendCorruptedBlood(g *damageGroup) {
	for _, v := range g.triggerGroup().events {
		if v.id == malice {
			return
		}
	}
	loss := min(f.gems.blood, g.damage.DamageOnHit()*g.damage.ExpectedHits())
	f.gems.blood -= loss
	f.gems.add("MaliceLifeLoss", loss)
}

func (f *fight) takeGemFreeze() {
	if f.frost.until > f.now+timeEpsilon {
		f.consumeFreeze()
		return
	}
	f.scavengeShards()
	f.usedInitialFreeze = true
}

func (f *fight) dischargeElements(v *gemTrigger, present [3]bool) {
	if present == [3]bool{} || !v.ready(f.now) {
		return
	}
	for i, yes := range present {
		if yes {
			f.consumeAilment(i)
		}
	}
	f.gems.add("ElementalDischarges", 1)
	for i, yes := range present {
		if yes {
			f.gems.add("DischargedAilments", 1)
			child := v.extra[i]
			child.casts++
			f.extraStrike(child.hit, 1)
		}
	}
}

const (
	consumableIgnite = iota
	consumableFreeze
	consumableShock
)

func (f *fight) ailmentsToConsume() [3]bool {
	return [3]bool{
		consumableIgnite: f.gems.igniteUntil > f.now+timeEpsilon,
		consumableFreeze: f.frost.until > f.now+timeEpsilon || f.gems.initialFreeze && !f.usedInitialFreeze,
		consumableShock:  f.gems.shockUntil > f.now+timeEpsilon,
	}
}

func (f *fight) consumeAilment(ailment int) {
	switch ailment {
	case consumableIgnite:
		f.scavengeShards()
		f.gems.extinguish(f.now)
		f.hazards.burns = nil
	case consumableFreeze:
		f.takeGemFreeze()
	case consumableShock:
		f.scavengeShards()
		f.gems.shockUntil = 0
		f.bolts.shockUntil = 0
	}
}

func (f *fight) observeGemStates(g *damageGroup, prior float64, electrocuted bool) {
	t := &f.gems
	if !t.track {
		return
	}
	f.igniteEvent(g, prior)
	chance, duration := f.galvanicChance(g)
	shocked := t.shocks.take(chance) > 0
	if shocked {
		f.actionGlory(g, "Shock")
		f.consumeGalvanic(g)
		t.shockUntil = f.now + duration
	}
	f.fireElectricEvents(g, shocked, electrocuted, duration)
}

func (f *fight) fireElectricEvents(g *damageGroup, shocked, electrocuted bool, duration float64) {
	if !shocked && !electrocuted {
		return
	}
	for _, v := range g.triggerGroup().events {
		f.electricEvent(v, shocked, duration)
	}
}

func (f *fight) electricEvent(v *gemTrigger, shocked bool, duration float64) {
	t := &f.gems
	switch v.id {
	case stormfire:
		if shocked {
			v.recordShock(f.now, duration, f.seconds)
		}
	case currentChain:
		targets := min(t.wet, 1+int(v.value("number_of_chains")))
		if targets > 0 && v.ready(f.now) {
			t.nearbyHits(v, "DeadlyCurrent", targets)
		}
	case staticShocks:
		if v.ready(f.now) {
			t.openPulses(v, f.now)
		}
	}
}

type pulseSource struct{ next, until, step float64 }

func (t *gemTimeline) openPulses(v *gemTrigger, now float64) {
	step := v.value("grounding_shocks_pulse_delay_ms") / 1000
	if step <= 0 {
		return
	}
	if v.pulse.step == 0 {
		t.pulses = append(t.pulses, v)
	} else {
		t.emit(v, now)
		if now+timeEpsilon < v.pulse.until {
			v.pulse.until = now + v.value("base_skill_effect_duration")/1000
			return
		}
	}
	v.pulse = pulseSource{now + step, now + v.value("base_skill_effect_duration")/1000, step}
	t.add("StaticShockSources", 1)
}

func (t *gemTimeline) emit(v *gemTrigger, now float64) {
	p := &v.pulse
	targets := min(t.nearby, int(v.value("grounding_shocks_maximum_targets_per_aoe")))
	for p.step > 0 && p.next <= now+timeEpsilon && p.next+timeEpsilon < p.until {
		t.nearbyHits(v, "StaticShock", targets)
		p.next += p.step
	}
}

func (t *gemTimeline) nearbyHits(v *gemTrigger, prefix string, n int) {
	t.add(prefix+"NearbyHits", float64(n))
	d := v.hit.hit.damage
	t.add(prefix+"NearbyDamage", d.Calculate(float64(n), nil).Hits)
}
