package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"math"
)

type consumableStates struct {
	shocked, electrocuted int
	igniteDPS             float64
}

func (v *gemTrigger) setupReactive(m build.Model, r *calculation.Result, source string) {
	switch v.id {
	case riftTrigger:
		assumption(r, source, "Для разломов задан общий запас соседних целей на начало боя. Сначала расходуется шок, затем электризация. Основная цель остаётся в области импульсов.")
	case pillarTrigger:
		if m.Config["enemyIgnited"].Value == "true" && (configured(m, "enemyIgniteDPS", 0) <= 0 || configured(m, "igniteRemainingSeconds", 0) <= 0) {
			missing(r, "enemyIgniteDPS", "Для столпа укажите урон и оставшееся время поджога в начале боя.")
		}
		assumption(r, source, "Столп использует оставшийся урон сильнейшего поджога. В сводке средний урон поджигавшего умения не обрывается при расходовании.")
	case fragmentSelf:
		assumption(r, source, "При достижении предела все накопленные двойники одновременно повторяют по одному попаданию исходных чар и исчезают.")
	case morrigan:
		assumption(r, source, "Усиление Морриган проверяет заморозку до удара. Защита действует с момента расходования, диапазон шипов показан отдельно.")
	}
}

func (f *fight) spawnMimic(v *gemTrigger) {
	b := v.linked
	b.expire(f.now)
	limit := int(v.value("support_tricksters_shard_maximum_active_mimics"))
	if limit <= 0 {
		return
	}
	b.expiry = append(b.expiry, f.now+v.value("base_skill_effect_duration")/1000)
	f.gems.add("FracturedMimicsCreated", 1)
	if len(b.expiry) < limit {
		return
	}
	b.expiry = nil
	v.hit.casts++
	scale := 1 + b.root.value("skill_used_by_fractured_mimic_spell_damage_+%_final")/100
	for range limit {
		f.scheduleSupportHit(v, 0, scale)
	}
}

func (f *fight) createRift(v *gemTrigger) {
	t, b := &f.gems, v.linked
	cost := int(b.root.value("consume_shock_or_electrocute_of_X_enemies_to_trigger_shocking_rift"))
	if cost <= 0 || t.shocked+t.electrocuted < cost {
		return
	}
	b.expire(f.now)
	if len(b.expiry) >= int(v.value("number_of_shocking_rifts_allowed")) {
		return
	}
	shocks := min(t.shocked, cost)
	t.shocked -= shocks
	t.electrocuted -= cost - shocks
	t.add("RiftShocksConsumed", float64(shocks))
	t.add("RiftElectrocutionsConsumed", float64(cost-shocks))
	speed := 1 + v.value("shocking_rift_speed_+%_per_shock_consumed")*float64(shocks)/100
	interval := v.value("shocking_rift_pulse_interval_ms") / 1000 / speed
	n := int(v.value("shocking_rift_number_of_pulses"))
	b.expiry = append(b.expiry, f.now+float64(n)*interval)
	v.hit.casts++
	for i := range n {
		factor := 1 + float64(i)*v.value("shocking_rift_damage_+%_final_per_pulse_performed")/100
		f.scheduleSupportHit(v, float64(i+1)*interval, factor)
	}
}

func (f *fight) createPillar(v *gemTrigger) {
	t := &f.gems
	if t.igniteDPS <= 0 || t.igniteUntil <= f.now+timeEpsilon || math.IsInf(t.igniteUntil, 1) {
		return
	}
	remaining := t.igniteDPS * (t.igniteUntil - f.now)
	f.scavengeShards()
	t.extinguish(f.now)
	f.hazards.burns = nil
	v.hit.casts++
	t.add("PillarIgniteConsumed", remaining)
	factor := remaining * v.value("support_flame_pillar_fire_damage_equal_to_%_of_remaining_ignite_damage") / 100
	f.scheduleSupportHit(v, v.value("flame_pillar_explosion_delay_ms")/1000, factor)
}

func (f *fight) morriganFactor(g *damageGroup) float64 {
	if f.frost.until <= f.now+timeEpsilon && (!f.gems.initialFreeze || f.usedInitialFreeze) {
		return 1
	}
	for _, v := range g.triggerGroup().events {
		if v.id != morrigan || v.credit.take(g.damage.ExpectedHits()) < 1 {
			continue
		}
		f.takeGemFreeze()
		if v.canLaunch(f.now) {
			if g.companion != nil {
				h := g.companion
				h.guard = v.value("morrigan_ward_gain_X_guard")
				h.guardEnd = f.now + v.value("base_skill_effect_duration")/1000
				f.gems.add("CompanionMorriganGuardGranted", h.guard)
			} else {
				f.naturesExchange(v)
			}
		}
		return 1 + v.linked.root.value("support_morrigans_refuge_damage_+%_final_vs_frozen_enemies")/100
	}
	return 1
}

func (f *fight) naturesExchange(v *gemTrigger) {
	guard := v.value("morrigan_ward_gain_X_guard")
	end := f.now + v.value("base_skill_effect_duration")/1000
	if d := f.defence; d != nil {
		d.series.chainGuard = guard
		d.series.guardEnd = end
	}
	f.gems.add("MorriganGuardGranted", guard)
	f.gems.add("MorriganGuardSeconds", min(f.seconds, end)-f.now)
	if s := f.gems.stats; s != nil {
		s["MorriganThornsColdMinimum"] = v.value("morrigan_ward_thorns_minimum_base_cold_damage")
		s["MorriganThornsColdMaximum"] = v.value("morrigan_ward_thorns_maximum_base_cold_damage")
	}
}
