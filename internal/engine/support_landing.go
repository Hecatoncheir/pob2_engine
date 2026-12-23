package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"slices"
)

const (
	footstepWave  = "SupportStompingGroundPlayer"
	spearCaltrops = "SupportCaltropsPlayer"
	slamBrambles  = "SupportBrambleslamPlayer"
	leapCrater    = "SupportCraterPlayer"
	reclamation   = "SupportXibaquasRendingPlayer"
	growthOne     = "SupportExplosiveGrowthPlayer"
	growthTwo     = "SupportExplosiveGrowthPlayerTwo"
	riftTrigger   = "SupportShockingRiftPlayer"
	pillarTrigger = "SupportFlamePillarPlayer"
	fragmentSelf  = "SupportTrickstersShardPlayer"
	morrigan      = "SupportMorrigansInsight"
)

type gemCascade struct {
	count        int
	delay, scale float64
	expiry       []float64
	root         gemRite
}

func (a supportAction) linkedSlot(id string) bool {
	switch id {
	case pillarTrigger:
		flat("CannotIgnite")(a, 1)
	case morrigan:
		flat("CannotFreeze")(a, 1)
		metric("CannotFreeze")(a, 1)
	case footstepWave, spearCaltrops, slamBrambles, leapCrater, reclamation, growthOne, growthTwo, riftTrigger, fragmentSelf:
	default:
		return false
	}
	return true
}

func (v *gemTrigger) startLinkedHit(g *damageGroup, a clientmeta.Action, level int) bool {
	v.linked = &gemCascade{root: gemRite{id: v.id, part: v.part, level: v.level}, scale: 1}
	v.part, v.level = a.Parts[0], level
	v.hit = v.linkedHit(g, a, level)
	if v.hit == nil {
		return false
	}
	cdLevel := level
	if len(a.Cooldown) == 1 && a.Cooldown[1][1] > 0 {
		cdLevel = 1
	}
	if !v.hit.prepareCooldown(a, cdLevel) {
		return false
	}
	if v.id == morrigan {
		return true
	}
	if v.hit.hit.damage.Stats["AverageDamage"] <= 0 {
		return false
	}
	g.children = append(g.children, v.hit)
	return true
}

func (v *gemTrigger) linkedHit(g *damageGroup, a clientmeta.Action, level int) *childAttack {
	d := g.damage
	switch {
	case v.id == morrigan:
		return triggeredPart(g, a, level, "Cold", 0)
	case v.id == fragmentSelf:
		// Копия повторяет именно поддержанные чары без повторного запуска поддержек.
	case a.Kind == "attack":
		d = childDamage(d, a, level, false)
	case a.Kind == "spell":
		element := "Physical"
		if v.id == riftTrigger {
			element = "Lightning"
		}
		d = triggeredPart(g, a, level, element, v.average(element)).hit.damage
	case v.id == reclamation || v.id == pillarTrigger:
		d = triggeredPart(g, a, level, "Fire", 1).hit.damage
	default:
		return nil
	}
	if a.Parts[0].Has("never_shock") {
		d.Mods.Add("CannotShock", modifier.Base, 1, a.ID)
	}
	if a.Parts[0].Has("never_ignite") {
		d.Mods.Add("CannotIgnite", modifier.Base, 1, a.ID)
	}
	return &childAttack{weightedAverage: true, hit: &damageGroup{id: a.ID, damage: d, index: g.index, automatic: true, grantedAttack: true}}
}

func (v *gemTrigger) setupLanding(m build.Model, r *calculation.Result, source string) {
	b := v.linked
	switch v.id {
	case footstepWave:
		b.count = int(configured(m, "travelFootsteps", 0))
		b.scale = v.value("stomping_ground_trigger_on_footstep_%_chance") / 100
		assumption(r, source, "Волны от шагов, достающих до цели, приходятся на завершение перемещения.")
	case reclamation:
		b.count = int(v.value("detonate_on_landing_maximum_number_of_corpses_to_detonate"))
		b.scale = configured(m, "corpseLife", 0) * v.value("corpse_explosion_monster_life_permillage_fire") / 1000
		b.delay = v.value("explosion_delay_ms") / 1000
		if b.scale <= 0 && configured(m, "nearbyCorpses", 0) > 0 {
			missing(r, "corpseLife", "Для взрыва укажите здоровье трупа.")
		}
		assumption(r, source, "Трупы взрываются один раз. Цель находится в области каждого взрыва.")
	case leapCrater:
		b.count = min(int(configured(m, "fissuresOnTarget", 1)), int(v.value("support_fissure_on_landing_create_X_fissures_on_impact")))
		assumption(r, source, "Учтены попадания трещин при приземлении. Взрыв от других умений не задан.")
	case growthOne, growthTwo:
		b.count = int(configured(m, "bloomsOnTarget", 0))
		if v.id == growthOne {
			b.count = min(b.count, 1)
		}
		b.delay = v.value("support_explosive_growth_explosion_delay_X_ms") / 1000
		assumption(r, source, "Заданное число цветков поражает цель после разрастания при каждом применении. Без разрастания взрывов нет.")
	case spearCaltrops, slamBrambles:
		v.setupHazard(m, r, source)
	default:
		v.setupReactive(m, r, source)
	}
}

func (v *gemTrigger) setupHazard(m build.Model, r *calculation.Result, source string) {
	b := v.linked
	b.count = int(configured(m, "hazardsCrossed", 0))
	b.delay = configured(m, "hazardDelay", 1)
	if b.delay >= v.value("base_skill_effect_duration")/1000 || b.delay < v.value("briarpatches_arming_time_ms")/1000 {
		b.count = 0
	}
	if v.id == slamBrambles {
		b.count = min(b.count, int(v.value("create_X_briar_thorns_on_slam")))
		if b.delay < .5 {
			b.scale *= 1 + v.value("hazard_damage_+%_final_for_first_500_ms_when_not_killed_by_self")/100
		}
		if m.Config["wetPlants"].Value == "true" {
			b.scale *= 1 + v.value("plant_skill_damage_+%_final_when_wet")/100
		}
	}
	assumption(r, source, "Учтены ловушки, которые цель пересекла после взведения и до истечения срока. Отсчёт начинается с завершения применения.")
}

func (f *fight) completedSupports(g *damageGroup) {
	if g.gale != nil {
		g.gale.start(f)
	}
	for _, v := range g.events {
		if v.linked == nil {
			continue
		}
		f.completedSupport(v)
	}
}
func (f *fight) completedSupport(v *gemTrigger) {
	b := v.linked
	if v.id == fragmentSelf {
		f.spawnMimic(v)
		return
	}
	if b.count == 0 || !v.canLaunch(f.now) {
		return
	}
	count := b.count
	if v.id == reclamation {
		count = min(count, f.gems.availableCorpses())
		f.spendCorpses(count)
		f.gems.add("ReclamationCorpses", float64(count))
	}
	if count <= 0 || b.scale <= 0 {
		return
	}
	v.hit.casts++
	for range count {
		f.scheduleSupportHit(v, b.delay, b.scale)
	}
}

func (v *gemTrigger) canLaunch(now float64) bool {
	return v.hit.hit.damage.Stats["Cooldown"] == 0 || v.ready(now)
}

func (f *fight) scheduleSupportHit(v *gemTrigger, delay, factor float64) {
	if factor <= 0 || f.now+delay > f.seconds+timeEpsilon {
		return
	}
	if delay <= timeEpsilon {
		f.extraStrike(v.hit.hit, factor)
		return
	}
	f.queueAttack(scheduledAttack{hit: v.hit.hit, at: f.now + delay, factor: factor})
}

func (b *gemCascade) expire(now float64) {
	b.expiry = slices.DeleteFunc(b.expiry, func(t float64) bool { return t <= now+timeEpsilon })
}
