package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Действие резерва не наносит урон. У обычных и дарованных предметом
// вестников для попадания используется второй набор параметров клиента.
func heraldHit(id string) (clientmeta.Action, bool) {
	if !strings.Contains(id, "HeraldOf") {
		return clientmeta.Action{}, false
	}
	chains := clientmeta.Actions(id)
	if len(chains) != 1 || chains[0].Unused || len(chains[0].Root.Parts) != 2 {
		return clientmeta.Action{}, false
	}
	a := chains[0].Root
	switch a.Parts[1].ID {
	case "HeraldOfIceOnKillPlayer", "UniqueHeraldOfIceOnKillPlayer", "HeraldOfThunderOnKillPlayer", "UniqueHeraldOfThunderOnKillPlayer":
		return a, true
	}
	return clientmeta.Action{}, false
}

// Для одиночной цели учитываются только задевающие её взрывы и разряды.
// Убийство и последующее попадание должны быть совершены другой атакой.
func heraldCount(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action) float64 {
	p := a.Parts[1]
	if p.Has("never_freeze") {
		r.Stats["CannotFreeze"] = 1
		return math.Max(0, math.Floor(configured(m, "heraldShatters", 0)))
	}
	r.Modifiers.Add("CannotShock", modifier.Base, 1, "herald.thunder")
	const k = "herald_of_thunder_storm_max_hits"
	cap := math.Floor(a.Parts[0].Value(g.Level, k) + a.QualityBonus(g.Quality, k))
	r.Stats["HeraldStormLimit"] = cap
	kills := math.Floor(configured(m, "heraldShockedKills", 0))
	hits := math.Floor(configured(m, "heraldFollowUps", 0))
	return max(0, min(kills*cap, hits))
}

func (c *Calculator) addHerald(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) string {
	p := a.Parts[1]
	weapon := c.held(m, "Weapon 1")
	if weapon.unverified || weapon.weapon == nil || p.Damage[g.Level] <= 0 {
		warn(r, source, "Для попадания вестника нужны распознанная основная рука и данные урона на этом уровне.")
		return ""
	}
	w := *weapon.weapon
	kind := "cold"
	if p.Has("never_shock") {
		kind = "lightning"
	}
	conversion := p.Stats["active_skill_base_physical_damage_%_to_convert_to_"+kind]
	// Урон и скорость оружия не определяют число срабатываний.
	s := r.Stats
	s["HeraldHits"] = heraldCount(m, r, g, a)
	s["HeraldRate"] = s["HeraldHits"] / max(.01, configured(m, "rotationSeconds", 10))
	s["AttackDamagePct"] = p.Damage[g.Level] / 100
	s["BaseSkillRadius"] = p.Stats["active_skill_base_area_of_effect_radius"] + a.QualityBonus(g.Quality, "active_skill_base_area_of_effect_radius")
	r.Modifiers.Add("Seconds", modifier.Base, 1, source)
	r.Modifiers.Add("Damage.attack", modifier.More, s["AttackDamagePct"]-100, source)
	r.Modifiers.Add("AlwaysHit", modifier.Base, 1, source)
	r.Modifiers.Add("AreaHit", modifier.Base, 1, source)
	addCritical(r, w.Crit, source)
	addAttackRanges(r, w, clientmeta.Attack{Element: kind, Conversion: conversion}, source, "weapon."+weapon.definition.ID)
	assumption(r, source, "Для вестника заданы события за весь бой. Укажите число задевающих цель взрывов или убийств под шоком и последующих попаданий атак. Без этих событий вклад равен нулю. Используется оружие основной руки.")
	return kind
}

// Вспомогательные умения обрабатываются отдельно в utilitySupports.
func globalReservation(id string) bool {
	if _, ok := heraldHit(id); ok {
		return true
	}
	if !clientmeta.HasTag(id, "Persistent") {
		return false
	}
	_, utility := utilityAction(id)
	return !utility
}

func reservedEffect(r *calculation.Result, active, id, source string) bool {
	if globalReservation(active) && heraldGlobal(id) {
		return true
	}
	return heraldBuffOnly(r, active, id, source)
}

// Глобальные поддержки постоянного умения применяются один раз после
// проверки резерва. Они действуют также на остальные группы персонажа.
func heraldGlobal(id string) bool {
	p, ok := supportPart(id)
	if ok && (p.ID == healingRunes || mysticSupport(p)) {
		return true
	}
	if !ok || len(p.Stats) != 1 || len(p.Flags)+len(p.Values) != 0 {
		return false
	}
	for k := range p.Stats {
		switch k {
		case "skill_reserves_X_life_permyriad_per_spirit_instead_of_spirit",
			"support_puppet_master_surpassing_chance_%_to_gain_1_puppeteer_stack_when_one_of_your_minions_is_revived",
			"support_mothers_declaration_intimidate_enemies_when_they_enter_your_presence_base_duration_ms",
			"support_seraphs_heart_enemy_hits_%_chance_to_treat_all_resistances_as_90%",
			"support_atmospheric_mana_spells_usable_without_mana_cost_for_X_ms_on_reaching_low_mana",
			"support_attack_damage_spirit_cost_attack_damage_+%_on_low_life",
			"support_minion_damage_spirit_cost_minion_damage_+%_while_missing_mana",
			"support_ignite_protection_spirit_cost_ignite_duration_on_self_+%_final",
			"support_shock_protection_spirit_cost_shock_duration_on_self_+%_final",
			"support_freeze_protection_spirit_cost_freeze_duration_on_self_+%_final":
			return true
		}
		return globalUtility(utilityStats[k][0])
	}
	return false
}
func (c *Calculator) heraldBonuses(m build.Model, r *calculation.Result, index int, group build.Group) {
	used := map[string]bool{}
	for i, g := range group.Gems[1:] {
		if !g.Enabled {
			continue
		}
		rule, reason := c.supportRule(group.Gems, g.ID, used)
		if reason != "" || rule.Costs[g.Level] <= 0 {
			continue
		}
		used[c.family(g.ID)] = true
		if !heraldGlobal(g.ID) {
			continue
		}
		source := gemSource(index, i+2, g)
		if !reservationSupport(m, r, g.ID, source) && !applyUtilitySupport(r, &r.Modifiers, g.ID, "", source) {
			warn(r, source, "Не рассчитана поддержка постоянного умения "+g.ID)
		}
	}
}

// У Вестников льда и грома нет числового усиления персонажа.
// Усиление этого бонуса не меняет урон попадания.
func heraldBuffOnly(r *calculation.Result, active, id, source string) bool {
	if _, ok := heraldHit(active); !ok {
		return false
	}
	p, ok := supportPart(id)
	if !ok || len(p.Stats) != 1 || len(p.Flags)+len(p.Values) > 0 || p.Stats["support_buffed_heralds_buff_effect_+%_final"] <= 0 {
		return false
	}
	diagnostic(r, "info", source, "Поддержка усиливает положительный эффект на персонаже. У этого вестника нет такого числового бонуса. Урон срабатывания не меняется.")
	return true
}

// Входная величина относится только к изменяемой части удара.
// Доля накопленной кровопотери складывается с ней уже после модификаторов.
func heraldHitDamage(m build.Model, r *calculation.Result, mods modifier.List, prefix, element string, base float64) float64 {
	scope := modifier.Scope{"attack": true, element: true, "area": true, "hit": true, "herald": true}
	amount := mods.Resolve("Damage", scope)
	herald := mods.Resolve("HeraldDamage", nil)
	amount.Increased += herald.Increased
	amount.MoreFactor *= herald.MoreFactor
	if proximity := mods.Resolve("CloseCombat", nil).Base; proximity > 0 {
		bonus := proximityBonus(m, proximity)
		r.Stats[prefix+"CloseCombatPct"] = bonus
		amount.MoreFactor *= 1 + bonus/100
		if m.Config["enemyDistance"].Value == "" {
			assumption(r, "config.enemyDistance", "Для «Боя вплотную» принято расстояние 2 м до цели взрыва.")
		}
	}
	extra := mods.Resolve("HeraldExtraChaos", nil).Base
	return amount.Apply(base*(1+extra/100), modifier.Exact)
}
