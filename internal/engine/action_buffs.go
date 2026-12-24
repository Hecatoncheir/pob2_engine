package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func applyArchmage(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	p := a.Parts[0]
	rate := p.Value(g.Level, "archmage_max_mana_permyriad_to_add_to_non_channelled_spell_mana_cost")
	gain := p.Stats["archmage_all_damage_%_to_gain_as_lightning_to_grant_to_non_channelling_spells_per_100_max_mana"]
	if rate == 0 || gain == 0 {
		warn(r, source, "Нет коэффициентов Архимага для выбранного уровня.")
		return
	}
	s := r.Stats
	s["ArchmageGainPct"] = rules.Number("archmage_gain", s["Mana"], gain)
	id := primaryGem(m).ID
	if !clientmeta.IsSpell(id) || clientmeta.HasTag(id, "Channel") || !clientmeta.HasTag(id, "Hit") {
		return
	}
	s["ArchmageCost"] = rules.Number("archmage_cost", s["Mana"], rate)
	r.Modifiers.Add("GainLightning", modifier.Base, s["ArchmageGainPct"], source)
}

type curseField struct {
	key      string
	elements []string
}

var curseFields = map[string]curseField{
	"EnfeeblePlayer":          {"damage_+%_final_to_apply", nil},
	"TemporalChainsPlayer":    {"base_skill_debuff_action_speed_+%_final_to_inflict", nil},
	"ElementalWeaknessPlayer": {"all_elements_resistance_%_to_apply", []string{"Fire", "Cold", "Lightning"}},
	"HypothermiaPlayer":       {"cold_damage_resistance_%_to_apply", []string{"Cold"}},
	"FlammabilityPlayer":      {"fire_damage_resistance_%_to_apply", []string{"Fire"}},
	"ConductivityPlayer":      {"lightning_damage_resistance_%_to_apply", []string{"Lightning"}},
	"DespairPlayer":           {"chaos_damage_resistance_%_to_apply", []string{"Chaos"}},
	"VulnerabilityPlayer":     {"total_armour_-_to_grant", nil},
}

func knownCurse(a clientmeta.Action) bool {
	_, ok := curseFields[a.ID]
	return a.Kind == "curse" && ok
}

// Условие «Цель проклята персонажем» соответствует уже наложенному
// проклятию. Сотворения вне окна измерения не расходуют ману в ротации.
// В Stats значение curse_delay_+% уже имеет знак. Отрицательное
// значение сокращает задержку, отдельные множители применяются после.
func curseDelay(mods modifier.List, seconds float64) float64 {
	if mods.Resolve("NoCurseDelay", nil).Known {
		return 0
	}
	if mods.Resolve("HexMaster", nil).Known {
		seconds *= 2
	}
	return max(0, mods.Resolve("CurseDelay", nil).Apply(seconds, modifier.Exact))
}

func applyCurse(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	amount, effect, mods := curseEffect(r, g, a, local, source)
	if mods == nil {
		return
	}
	p := a.Parts[0]
	base := p.Value(g.Level, "base_skill_effect_duration") / 1000
	base = mods.Resolve("CurseDuration", nil).Apply(base, modifier.Exact)
	if baseCost := clientmeta.Level(g.ID, g.Level).Mana; baseCost >= 0 {
		amount := mods.Resolve("ManaCost", nil).Apply(float64(baseCost), modifier.Exact)
		r.Stats[a.ID+"ManaCost"] = mods.Resolve("SkillCost", nil).Apply(amount, modifier.Floor)
	}
	r.Stats[a.ID+"Duration"] = mods.Resolve("SkillDuration", nil).Apply(base, modifier.Exact)
	r.Stats[a.ID+"Delay"] = curseDelay(mods, p.Value(g.Level, "curse_delay_duration_ms")/1000)
	radius := p.Value(g.Level, "active_skill_base_area_of_effect_radius") / 10
	r.Stats[a.ID+"Radius"] = radius * math.Sqrt(max(0, mods.Resolve("CurseArea", nil).Apply(1, modifier.Exact)))
	r.Stats[a.ID+"Magnitude"] = amount
	curseWindows(m, r.Stats, a.ID, local)
	if m.Config["enemyCursedByYou"].Value != "true" {
		diagnostic(r, "info", source, "Для применения проклятия включите условие «Цель проклята персонажем».")
		return
	}
	if local.Resolve("ReflectCurse", nil).Known {
		if !curseLevelAllowed(m, r, p, g.Level, source) {
			return
		}
		r.Stats[a.ID+"Reflected"] = amount
		r.Stats["CursesIgnoringLimit"]++
	} else if !activeCurse(m, r, p, g.Level, source) {
		return
	}
	activateCurse(m, r, g, a, source, amount, effect)
}
func curseEffect(r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) (float64, float64, modifier.List) {
	p, field := a.Parts[0], curseFields[a.ID]
	key := "base_skill_buff_" + field.key
	if a.ID == "TemporalChainsPlayer" {
		key = field.key
	}
	value := p.Value(g.Level, key)
	if value == 0 {
		warn(r, source, "Неизвестна величина проклятия на этом уровне.")
		return 0, 0, nil
	}
	mods := append(utilityModifiers(r), local...)
	mods.Add("CurseEffect", modifier.Increase, a.QualityBonus(g.Quality, "curse_effect_+%"), source+".quality")
	effect := mods.Resolve("CurseEffect", nil).Apply(1, modifier.Exact)
	return rules.Number("curse_reduction", value, effect), effect, mods
}

func activateCurse(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string, amount, effect float64) {
	p, field := a.Parts[0], curseFields[a.ID]
	r.Stats[a.ID+"Active"] = 1
	if r.Stats[a.ID+"SpreadPerKill"] > 0 {
		r.Stats[a.ID+"Transfers"] = r.Stats[a.ID+"SpreadPerKill"] * math.Floor(configured(m, "cursedKillsPerSecond", 0)*configured(m, "rotationSeconds", 10))
	}
	r.Stats["ActiveCurses"]++
	switch a.ID {
	case "EnfeeblePlayer":
		r.Modifiers.Add("DamageTaken", modifier.More, -min(100, amount), source)
	case "TemporalChainsPlayer":
		r.Stats["EnemyActionSpeedMultiplier"] = max(0, 1-amount/100)
		slow := rules.Number("curse_reduction", p.Value(g.Level, "base_temporal_chains_other_buff_time_passed_+%_to_apply"), effect)
		applySlowerExpiry(r, slow, source)
	case "VulnerabilityPlayer":
		r.Stats["CurseArmourReduction"] = amount
	}
	for _, element := range field.elements {
		r.Modifiers.Add("Enemy"+element+"Resist", modifier.Base, -amount, source)
	}
	assumption(r, source, "Проклятие уже наложено и действует всё время расчёта. Повторное сотворение и перемещение цели не моделируются.")
}

// Эффект на персонаже зависит в том числе от освящённой земли,
// которая может быть задана группой после самого проклятия.
func reflectedCurses(r *calculation.Result) {
	if r.Stats["CursesIgnoringLimit"] == 0 {
		return
	}
	for _, id := range []string{"ElementalWeaknessPlayer", "HypothermiaPlayer", "FlammabilityPlayer", "ConductivityPlayer", "DespairPlayer"} {
		amount := r.Stats[id+"Reflected"]
		if amount <= 0 {
			continue
		}
		penalty := max(0, r.Modifiers.Resolve("CurseEffectOnSelf", nil).Apply(amount, modifier.Floor))
		r.Stats[id+"SelfPenalty"] = penalty
		for _, element := range curseFields[id].elements {
			r.Modifiers.Add(element+"Resist", modifier.Base, -penalty, id+".reflection")
		}
	}
}

func activeCurse(m build.Model, r *calculation.Result, p clientmeta.Part, level int, source string) bool {
	if !curseLevelAllowed(m, r, p, level, source) {
		return false
	}
	if r.Stats["ActiveCurses"]-r.Stats["CursesIgnoringLimit"] >= 1+r.Modifiers.Resolve("ExtraCurse", nil).Base {
		warn(r, source, "Превышен предел проклятий. Приоритет у первых включённых групп.")
		return false
	}
	return true
}

func curseLevelAllowed(m build.Model, r *calculation.Result, p clientmeta.Part, level int, source string) bool {
	limit := p.Value(level, "skill_curses_cannot_apply_to_targets_above_level")
	target := configured(m, "enemyLevel", configured(m, "areaLevel", float64(profileLevel(m))))
	if limit > 0 && target > limit {
		diagnostic(r, "info", source, "Уровень цели выше предела действия проклятия.")
		return false
	}
	return true
}

func globalUtility(key string) bool {
	switch key {
	case "Accuracy", "ManaRegenRate", "LifeRegenPct", "LifeOnKillPct", "LifeFlaskRecovery", "ThornsDamage":
		return true
	}
	return false
}

var curseSupportStats = map[string][2]string{
	"base_skill_area_of_effect_+%":                         {"CurseArea", modifier.Increase},
	"support_inspiration_cost_+%_final":                    {"SkillCost", modifier.More},
	"support_more_duration_skill_effect_duration_+%_final": {"SkillDuration", modifier.More},
	"curse_effect_+%":                                      {"CurseEffect", modifier.Increase},
	"support_focus_curse_curse_delay_+%_final":             {"CurseDelay", modifier.More},
	"support_ritual_curse_curse_delay_+%_final":            {"CurseDelay", modifier.More},
	"curse_area_of_effect_+%":                              {"CurseArea", modifier.Increase},
}

func curseSupport(mods *modifier.List, field curseField, support string, p clientmeta.Part, source string) bool {
	if len(field.elements) > 0 && support == "SupportAtzirisAllurePlayer" && p.Has("curses_reflected_to_self") && p.Has("curse_ignores_curse_limit") {
		mods.Add("ReflectCurse", modifier.Base, 1, source)
		return true
	}

	if len(p.Stats) == 0 || len(p.Flags) != 0 || len(p.Values) != 0 || len(p.Base) != 0 {
		return false
	}
	for k := range p.Stats {
		if curseSupportStats[k][0] == "" {
			return false
		}
	}
	for k, v := range p.Stats {
		rule := curseSupportStats[k]
		mods.Add(rule[0], rule[1], v, source)
	}
	return true
}

func applySlowerExpiry(r *calculation.Result, slow float64, source string) {
	// Проклятие не замедляет собственное истечение.
	if slow >= 100 {
		warn(r, source, "Для бесконечного эффекта не рассчитано время истечения.")
		return
	}
	factor := 1 / (1 - slow/100)
	r.Stats["EnemyAilmentDurationMultiplier"] = factor
	for _, name := range []string{"Damaging", "Shock", "Chill", "Freeze", "Electrocute"} {
		r.Modifiers.Add(name+"Duration", modifier.More, (factor-1)*100, source)
	}
}

func enemyHitInterval(m build.Model, s map[string]float64) float64 {
	interval := configured(m, "incomingInterval", 0)
	speed, ok := s["EnemyActionSpeedMultiplier"]
	if !ok || interval < 0.1 {
		return interval
	}
	if speed <= 0 {
		return 0
	}
	return interval / speed
}
