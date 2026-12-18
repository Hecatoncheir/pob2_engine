package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
)

func passiveBuff(c clientmeta.Chain) bool {
	if c.Unused || len(c.Linked) > 0 || len(c.Root.Parts) != 1 {
		return false
	}
	switch c.Root.ID {
	case platingAction, revelryAction, grimAction, cloakAction, emergencyReload, shardScavenger, pinnacleAction:
		return true
	case pactAction, batteryAction, avatarAction, trinityAction, sacrificeAction, marchAction:
		return true
	case "MetaRemnantsOfKalguurPlayer", "AscendancyMetaRemnantsOfKalguurPlayer":
		return true
	case "SorceryWardPlayer", "SirensScalesPlayer", "LeylinesPlayer", "PowerLeylinesPlayer", "AscendancyLeylinesPlayer", "OakswornFlamePlayer":
		return true
	case "SiphonElementsPlayer", "BastionOfLightPlayer", "VirtuousBarrierPlayer", "ChargeRegulationPlayer", arenaBlood:
		return true
	case "BarkskinPlayer", "MalicePlayer", "AttritionPlayer", "OverwhelmingPresencePlayer", "JaggedEdgePlayer", "CeaselessRagePlayer", "EternalRagePlayer":
		return true
	case "WitheringPresencePlayer", "UniqueWitheringPresencePlayer", "BerserkPlayer", "ElementalConfluxPlayer", "TimeOfNeedPlayer", "AlchemistsBoonPlayer":
		return true
	}
	return false
}

func applyPassiveBuff(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	value := func(key string) float64 { return a.Parts[0].Value(g.Level, key) + a.QualityBonus(g.Quality, key) }
	s := r.Stats
	mods := append(utilityModifiers(r), local...)
	duration := mods.Resolve("SkillDuration", nil).Apply(value("base_skill_effect_duration")/1000, modifier.Exact)
	switch a.ID {
	case platingAction, revelryAction:
		salvageBuff(m, r, a.ID, value, duration, source)
	case grimAction:
		s["DarknessCritRegen"] = value("skill_buff_grants_base_darkness_regeneration_per_minute_if_have_crit_recently") / 60
		s["DarknessCountPct"] = value("skill_buff_grants_skills_count_as_consuming_darkness_amount_+%")
	case cloakAction:
		s["GuardPerDarkness"] = value("skill_buff_grants_gain_X_guard_per_darkness_consumed")
		s["DarknessGuardSeconds"] = value("skill_buff_grants_guard_on_darkness_consumed_duration_ms") / 1000
	case emergencyReload, shardScavenger, pinnacleAction:
		instantBuff(r, g, a, mods, value, duration, source)
	case sacrificeAction, marchAction:
		revivalAura(r, a, g, value, source)
	case avatarAction, trinityAction:
		elementalAura(m, r, a, g, value, duration, source)
	case pactAction, batteryAction:
		spellAura(m, r, a, g, value, source)
	case "MetaRemnantsOfKalguurPlayer", "AscendancyMetaRemnantsOfKalguurPlayer":
		wardRemnants(m, r, g, a, local, source)
	case "SorceryWardPlayer", "SirensScalesPlayer", "LeylinesPlayer", "PowerLeylinesPlayer", "AscendancyLeylinesPlayer":
		wardBuff(m, r, g, a, source)
	case "OakswornFlamePlayer":
		key := "skill_leylines_all_damage_%_to_gain_as_fire"
		s["OakswornGainFirePct"] = value(key)
		s["OakswornPathSeconds"] = value("skill_leylines_lifetime_ms") / 1000
		s["OakswornRespawnSeconds"] = value("skill_leylines_respawn_time_ms") / 1000
		if m.Config["onOakswornRoots"].Value == "true" {
			r.Modifiers.Add("GainFire", modifier.Base, value(key), source)
			assumption(r, source, "Во всех учтённых попаданиях персонаж находится над корнями. Перемещение между корнями задаётся выбором сценария.")
		}
	case "SiphonElementsPlayer":
		siphonElements(r, value, source)
	case "BastionOfLightPlayer":
		bastionLight(m, r, value, duration, source)
	case "ChargeRegulationPlayer":
		chargeRegulation(r, value, source)
	case arenaBlood:
		arenaBloodBuff(r, value, source)
	case "BarkskinPlayer":
		applyBarkskin(m, r, duration, value("barkskin_armour_to_gain_as_%_of_energy_shield_lost_to_enemy_hits"), source)
	case "JaggedEdgePlayer":
		jaggedEdges(m, r, g, a, mods, source)
	case "MalicePlayer", "AttritionPlayer", "OverwhelmingPresencePlayer":
		presenceBuff(m, r, g, a, duration, source)
	case "EternalRagePlayer", "CeaselessRagePlayer":
		r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
		r.Modifiers.Add("RageRegenRate", modifier.Base, value("ceaseless_rage_base_rage_regeneration_per_minute")/60, source)
	case "WitheringPresencePlayer", "UniqueWitheringPresencePlayer":
		interval := value("skill_withering_presence_frequency_ms") / 1000
		witherPresence(m, r, duration, interval, source)
	case "BerserkPlayer":
		r.Modifiers.Add("RageEffect", modifier.Increase, value("skill_base_rage_effect_+%_to_apply"), source)
		if m.Config["losingRage"].Value != "true" {
			s["BerserkLossPerRage"] = s["Life"] * value("skill_base_life_loss_%_per_minute_per_rage_while_not_losing_rage_to_apply") / 6000
		}
	case "ElementalConfluxPlayer":
		s["ConfluxPeriod"] = duration
		conflux(m, r, source, value("skill_elemental_conflux_active_element_damage_+%_final"))
	case "AlchemistsBoonPlayer":
		s["BoonChargesPerSecond"] = value("skill_alchemists_boon_generate_x_charges_for_any_flask_per_minute") / 60
		s["AllyFlaskRecoveryPct"] = value("recovery_from_flasks_applies_to_allies_in_presence_%")
	case "TimeOfNeedPlayer":
		rate := mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact)
		if rate > 0 {
			s["TimeOfNeedInterval"] = value("base_cooldown_modifiable_repeat_interval_ms") / 1000 / rate
			s["TimeOfNeedHeal"] = value("skill_time_of_need_gain_x_life")
		}
		assumption(r, source, "Благословение снимает проклятия и стихийные состояния в момент срабатывания. Время их получения задаётся в условиях боя.")
	}
}

func conflux(m build.Model, r *calculation.Result, source string, more float64) {
	index := int(configured(m, "confluxElement", 0))
	if index == 0 {
		more /= 3
		assumption(r, source, "Для стихийного слияния приняты равные вероятности стихий. В условиях можно выбрать конкретную стихию.")
	}
	for i, element := range []string{"fire", "cold", "lightning"} {
		if index == 0 || index == i+1 {
			r.Modifiers.Add("Damage."+element, modifier.More, more, source)
		}
	}
	r.Stats["ConfluxMorePct"] = more
}

func witherPresence(m build.Model, r *calculation.Result, duration, interval float64, source string) {
	s := r.Stats
	s["WitheringPresenceInterval"], s["WitheringPresenceDuration"] = interval, duration
	if interval <= 0 || duration <= 0 {
		warn(r, source, "Неизвестны период или длительность Истощения.")
		return
	}
	radius := clientmeta.Hazards().Presence * math.Sqrt(max(0, r.Modifiers.Resolve("PresenceArea", nil).Apply(1, modifier.Exact)))
	if configured(m, "presenceDistance", configured(m, "enemyDistance", 0)) > radius {
		return
	}
	if m.Config["presenceSeconds"].Value == "" && m.Config["witheredStacks"].Value == "" {
		assumption(r, source, "Истощение оценено для цели, которая остаётся в области до конца ротации.")
	}
	elapsed := configured(m, "presenceSeconds", configured(m, "rotationSeconds", 10))
	pulses := func(t float64) float64 { return math.Floor(max(0, t)/interval + timeEpsilon) }
	s["WitheringPresenceStacks"] = min(clientmeta.Ailments().WitherLimit, pulses(elapsed)-pulses(elapsed-duration))
}

type buffPulse struct {
	period, next, heal, count, restored, loss, flaskRate, capacity, generated float64
}

func newBuffPulse(s map[string]float64) buffPulse {
	period := s["TimeOfNeedInterval"]
	return buffPulse{period: period, next: period, heal: s["TimeOfNeedHeal"], loss: s["BerserkLossPerRage"], flaskRate: s["BoonChargesPerSecond"], capacity: s["ManaFlaskCapacity"]}
}

func (f *fight) advanceBuffs(now float64) {
	b := &f.pulse
	from := f.now
	if b.loss > 0 {
		f.life.loss = b.loss * math.Floor(f.rage.current)
	}
	if b.flaskRate > 0 {
		gain := math.Floor(now*b.flaskRate+timeEpsilon) - math.Floor(from*b.flaskRate+timeEpsilon)
		gain = min(gain, max(0, b.capacity-f.chargeFlask))
		f.chargeFlask += gain
		b.generated += gain
	}
	for b.period > timeEpsilon && b.next <= now+timeEpsilon {
		f.rewards.bloodDrops.refill(f, from, b.next)
		if f.passive.canRecover {
			before := f.life.current
			f.life.restore(b.heal)
			b.restored += f.life.current - before
		}
		b.count++
		from = b.next
		b.next += b.period
	}
	f.rewards.bloodDrops.refill(f, from, now)
}

func (b buffPulse) report(s map[string]float64) {
	if b.period > 0 {
		s["TimeOfNeedPulses"], s["TimeOfNeedRestored"] = b.count, b.restored
	}
	if b.flaskRate > 0 {
		s["BoonManaChargesGained"] = b.generated
	}
}

// Эти поддержки резервируют дух у постоянного умения, а их эффект
// распространяется на персонажа, в том числе на другие группы.
func reservationSupport(m build.Model, r *calculation.Result, id, source string) bool {
	p, ok := supportPart(id)
	if !ok {
		return false
	}
	if mysticSupport(p) {
		mysticismBonus(r, p)
		return true
	}
	if p.ID == healingRunes {
		return healingSupport(m, r, p, source)
	}
	if len(p.Stats) != 1 || len(p.Flags) != 0 {
		return false
	}
	for key, v := range p.Stats {
		return applyReservation(m, r, id, source, key, v)
	}
	return false
}

func applyReservation(m build.Model, r *calculation.Result, id, source, key string, v float64) bool {
	switch key {
	case "skill_reserves_X_life_permyriad_per_spirit_instead_of_spirit":
		// Перевод уже выполнен при резервировании группы в addGemCost.
		return v > 0 && float64(resource.Skill(id).LifePerSpirit) == v
	case "support_puppet_master_surpassing_chance_%_to_gain_1_puppeteer_stack_when_one_of_your_minions_is_revived":
		puppetBonus(m, r, v, source)
	case "support_mothers_declaration_intimidate_enemies_when_they_enter_your_presence_base_duration_ms":
		declaration(m, r, v/1000, source)
	case "support_seraphs_heart_enemy_hits_%_chance_to_treat_all_resistances_as_90%":
		r.Stats["SeraphsHeartChancePct"] = max(r.Stats["SeraphsHeartChancePct"], v)
	case "support_atmospheric_mana_spells_usable_without_mana_cost_for_X_ms_on_reaching_low_mana":
		assumption(r, source, "После перехода через порог малого запаса маны чары и срабатывания пропускают оплату маной только при её нехватке. Остальные затраты сохраняются.")
		r.Stats["AtmosphericManaSeconds"] = max(r.Stats["AtmosphericManaSeconds"], v/1000)
	case "support_attack_damage_spirit_cost_attack_damage_+%_on_low_life":
		if m.Config["lowLife"].Value == "true" {
			r.Modifiers.Add("Damage.attack", modifier.Increase, v, source)
		}
	case "support_minion_damage_spirit_cost_minion_damage_+%_while_missing_mana":
		mana := r.Stats["Mana"]
		if configured(m, "initialMana", r.Stats["ManaUnreserved"]) < mana {
			r.Modifiers.Add("MinionDamage", modifier.Increase, v, source)
		}
	case "support_ignite_protection_spirit_cost_ignite_duration_on_self_+%_final":
		incomingDuration(m, r, "Ignite", v, source)
	case "support_shock_protection_spirit_cost_shock_duration_on_self_+%_final":
		incomingDuration(m, r, "Shock", v, source)
	case "support_freeze_protection_spirit_cost_freeze_duration_on_self_+%_final":
		incomingDuration(m, r, "Freeze", v, source)
	default:
		return false
	}
	return true
}

func incomingDuration(m build.Model, r *calculation.Result, name string, v float64, source string) {
	key := "Incoming" + name + "Duration"
	r.Modifiers.Add(key, modifier.More, v, source)
	duration := r.Modifiers.Resolve(key, nil)
	r.Stats[key+"Multiplier"] = duration.Apply(1, modifier.Exact)
	if seconds := configured(m, "incomingDuration", 0); seconds > 0 {
		r.Stats["Incoming"+name+"Seconds"] = duration.Apply(seconds, modifier.Exact)
	}
}
