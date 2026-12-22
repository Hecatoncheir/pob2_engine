package engine

import (
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Отдельные эффекты срабатывают только при получении удара, перемещении
// или убийстве. Они не расходуют время каждого цикла атак по одной цели.
func utilityAction(id string) (clientmeta.Chain, bool) {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return clientmeta.Chain{}, false
	}
	a := chains[0]
	if knownCurse(a.Root) || auraFields[a.Root.ID] != nil || passiveBuff(a) {
		return a, true
	}
	switch a.Root.ID {
	case legacyAction:
		return a, len(a.Linked) == 1 && len(a.Linked[0].Parts) == 1 && a.Linked[0].ID == "SupportEnduringLegacyReservationPlayer"
	case blasphemyAction:
		return a, len(a.Linked) == 1 && len(a.Linked[0].Parts) == 1 && a.Linked[0].ID == "SupportBlasphemyPlayer"
	case "ArchmagePlayer", "BlinkReservationPlayer", "HeartOfIcePlayer", "FreezingMarkPlayer":
		return a, true
	case "GhostDancePlayer", "ShroudPlayer", "LifeRemnantsPlayer", "ScrapCollectorPlayer", queenProcessionAction, consecrateAction:
		return a, true
	case "ScapegoatPlayer", "WindDancerPlayer":
		return a, len(a.Linked) == 1 && len(a.Linked[0].Parts) > 0
	case plagueHerald:
		return a, !a.Unused && len(a.Linked) == 0
	case decayHerald:
		return a, isDecayHerald(a)
	case "HeraldOfAshPlayer", "HeraldOfBloodPlayer", queenHeraldAction:
		return a, len(a.Root.Parts) > 1
	case "UniqueHeraldOfAshPlayer":
		a.Root.ID = "HeraldOfAshPlayer"
		return a, len(a.Root.Parts) > 1
	}
	return clientmeta.Chain{}, false
}

func (c *Calculator) utilitySkills(m build.Model, r *calculation.Result) {
	seen := map[string]bool{}
	for i, group := range m.Groups {
		if !included(group, true) {
			continue
		}
		g := group.Gems[0]
		chain, ok := utilityAction(g.ID)
		if !ok || (chain.Root.Has("HasReservation") && r.Stats["SpiritReservationDeficit"] > 0) {
			continue
		}
		source := gemSource(i+1, 1, g)
		key := utilityKey(chain, g.ID)
		if seen[key] {
			warn(r, source, "Повторное вспомогательное умение не складывается с первым.")
			continue
		}
		seen[key] = true
		c.utilityGroup(m, r, group.Gems, i+1, chain, source)
	}
	checkQueenOverlap(r)
}

func (c *Calculator) utilityGroup(m build.Model, r *calculation.Result, gems []build.Gem, index int, chain clientmeta.Chain, source string) {
	g := gems[0]
	if chain.Root.ID != legacyAction && chain.Root.ID != blasphemyAction {
		if index == m.MainGroup && chain.Root.ID == decayHerald {
			sequence{chain, g.Level, g.Quality}.describe(r)
		}
		mods := c.utilitySupports(m, r, gems, index, chain.Root.ID)
		c.applyUtility(m, r, g, chain, mods, source)
		return
	}
	if index == m.MainGroup {
		sequence{chain, g.Level, g.Quality}.describe(r)
	}
	support := chain.Linked[0].Parts[0]
	if chain.Root.ID == legacyAction {
		applyLegacy(r, gems, index, support)
		return
	}
	applyBlasphemy(m, r, gems, index, support)
}

func utilityKey(chain clientmeta.Chain, id string) string {
	if chain.Root.ID == "HeraldOfAshPlayer" {
		return chain.Root.ID
	}
	return id
}

// Прибавки от камней основной группы действуют только внутри неё.
func utilityModifiers(r *calculation.Result) modifier.List {
	return withoutGemModifiers(r.Modifiers)
}

func withoutGemModifiers(mods modifier.List) modifier.List {
	var result modifier.List
	for _, m := range mods {
		if !strings.HasPrefix(m.Source, "gem.") {
			result = append(result, m)
		}
	}
	return result
}

func (c *Calculator) applyUtility(m build.Model, r *calculation.Result, g build.Gem, chain clientmeta.Chain, mods modifier.List, source string) {
	a := chain.Root
	p := a.Parts[0]
	s := r.Stats
	if passiveBuff(chain) {
		applyPassiveBuff(m, r, g, a, mods, source)
		return
	}
	if fields := auraFields[a.ID]; fields != nil {
		applyAura(r, g, a, source, fields)
		return
	}
	if knownCurse(a) {
		applyCurse(m, r, g, a, mods, source)
		return
	}
	switch a.ID {
	case "FreezingMarkPlayer":
		prepareFreezingMark(r, g, a, mods, source)
	case "HeartOfIcePlayer":
		r.Modifiers.Add("HeartOfIceLevel", modifier.Base, float64(g.Level), source)
		s["HeartOfIceChillMorePct"] = a.QualityBonus(g.Quality, "active_skill_chill_effect_+%_final")
	case "BlinkReservationPlayer":
		speed := append(utilityModifiers(r), mods...).Resolve("CooldownRecovery", nil)
		s["BlinkCooldownRecoveryPct"] = float64(g.Quality) * .5
		speed.Increased += s["BlinkCooldownRecoveryPct"]
		if rate := speed.Apply(1, modifier.Exact); rate > 0 {
			s["BlinkCooldown"] = clientmeta.BlinkCooldown(g.Level) / rate
		}
	case "ArchmagePlayer":
		applyArchmage(m, r, g, a, source)
	case "ScrapCollectorPlayer":
		prepareScrap(m, r, g, a, mods, source)
	case "LifeRemnantsPlayer":
		prepareRemnants(m, r, g, a, mods, source)
	case "GhostDancePlayer":
		s["GhostShroudsMax"] = p.Stats["ghost_dance_max_stacks"]
		rate := utilityModifiers(r).Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact)
		if rate > 0 {
			s["GhostShroudInterval"] = clientmeta.UtilityValue(a.ID, g.Level) / 1000 / rate
		}
		s["GhostDanceRegenPerSecond"] = s["Evasion"] * p.Stats["skill_base_ghost_dance_grants_%_evasion_as_es_regeneration_per_minute_if_have_lost_ghost_dance_shroud_recently"] / 6000
		assumption(r, source, "Восстановление щита после потери покрова показано отдельно. Расход и повторное получение покровов в серии ударов не моделируются.")
	case "WindDancerPlayer":
		windStages(m, r, g, chain, source)
	case plagueHerald:
		plagueEffect(m, r, g, a, mods, source)
	case decayHerald:
		decayEffect(m, r, g, chain, mods, source)
	case "HeraldOfBloodPlayer":
		if s["SpiritReservationDeficit"] == 0 {
			applyBloodHerald(m, g, r, a, mods)
		}
	case queenHeraldAction:
		c.applyQueenHerald(m, r, g, a, mods, source)
	case queenProcessionAction:
		applyQueenProcession(m, r, g, a, mods, source)
	case consecrateAction:
		c.applyConsecrate(m, r, g, a, mods, source)
	case "HeraldOfAshPlayer":
		key := "herald_of_ash_%_overkill_damage_as_fire_attack_damage"
		s["HeraldOverkillThresholdPct"] = p.Stats["herald_of_ash_overkill_threshold_%"]
		s["HeraldOverkillAsFirePct"] = a.Parts[1].Values[g.Level][key] + a.Quality[key]*float64(g.Quality)/1000
		assumption(r, source, "Для Вестника огня показаны порог и доля избыточного урона. Взрыв от убийства соседней цели не включён в урон по одной цели.")
	case "ShroudPlayer", "ScapegoatPlayer":
		utilityShade(r, g, chain, mods, source)
	}
}

func windStages(m build.Model, r *calculation.Result, g build.Gem, c clientmeta.Chain, source string) {
	props := c.Root.Parts[0].Stats
	n := float64(buffCount(m, r, "windStages", int(props["wind_dancer_maximum_number_of_stages"])))
	s := r.Stats
	s["WindStageInterval"] = clientmeta.UtilityValue(c.Root.ID, g.Level) / 1000
	s["WindStages"] = n
	s["WindEvasionMorePct"] = n * props["wind_dancer_evasion_rating_+%_final_per_stage"]
	s["Evasion"] = math.Floor(s["Evasion"] * (1 + s["WindEvasionMorePct"]/100))
	trigger := c.Linked[0]
	part := trigger.Parts[0]
	key := "active_skill_base_area_of_effect_radius"
	s["WindRadiusBase"] = (part.Stats[key] + float64(g.Quality)*trigger.Quality[key]/1000) / 10
	s["WindAreaMorePct"] = n * part.Stats["wind_dancer_area_of_effect_+%_final_per_stage"]
	s["WindDamagePct"] = part.Damage[g.Level] / 100 * (1 + n*part.Stats["wind_dancer_damage_+%_final_per_stage"]/100)
	assumption(r, source, "Уклонение рассчитано для заданного числа стадий (по умолчанию 0). Ответный удар при потере стадий не входит в ротацию.")
}

func utilityShade(r *calculation.Result, g build.Gem, c clientmeta.Chain, local modifier.List, source string) {
	a := c.Root
	prefix := "Shroud"
	if a.ID == "ScapegoatPlayer" {
		prefix = "Scapegoat"
		a = c.Linked[0]
	}
	mods := append(local, utilityModifiers(r)...)
	mods.Add("ShadeLife", modifier.Increase, c.Root.Quality["shade_maximum_life_+%"]*float64(g.Quality)/1000, source)
	s := r.Stats
	cooldown := a.Cooldown[g.Level]
	rate := mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact)
	if rate > 0 {
		s[prefix+"Cooldown"] = float64(cooldown[1]) / 1000 / rate
	}
	s[prefix+"Uses"] = float64(cooldown[0])
	if !a.Has("Instant") {
		s[prefix+"Uses"] += mods.Resolve("ExtraCooldownUses", nil).Base
	}
	s[prefix+"ShadeResistance"] = mods.Resolve("ShadeElementalResistance", nil).Base
	duration := mods.Resolve("SkillDuration", nil)
	duration.Increased += mods.Resolve("ShadeDuration", nil).Increased
	s[prefix+"ShadeDuration"] = duration.Apply(6, modifier.Exact)
	s["ShadeInterceptPct"] = mods.Resolve("ShadeIntercept", nil).Base
	s["ShadeRecoupPct"] = mods.Resolve("ShadeRecoup", nil).Base
	life := a.Parts[0].Values[g.Level]["skill_shade_base_maximum_life"]
	if prefix == "Scapegoat" {
		life = clientmeta.UtilityValue(a.ID, g.Level)
	}
	if life <= 0 {
		warn(r, source, "Нет базового здоровья тени, созданной при получении удара. Её поглощение урона не рассчитано.")
		return
	}
	s[prefix+"ShadeLife"] = mods.Resolve("ShadeLife", nil).Apply(life, modifier.Floor)
	if mods.Resolve("DoubleCooldownUses", nil).Known {
		s[prefix+"Uses"] *= 2
	}
	if prefix == "Shroud" {
		s["ShroudBlindEffectPct"] = mods.Resolve("BlindEffect", nil).Increased
		s["ShroudDarknessOnStealth"] = min(30+mods.Resolve("MaxDarkness", nil).Base, mods.Resolve("DarknessOnStealth", nil).Base)
		s["ShadeLife"] = s["ShroudShadeLife"]
		s["ShadeDuration"] = s["ShroudShadeDuration"]
		s["ShroudAttackPct"] = a.Parts[0].Damage[g.Level] / 100
		assumption(r, source, "Завеса используется для перемещения. Её удар и ослепление не включены в повторяющуюся ротацию.")
	}
}

// Локальные прибавки конкретной тени не должны усиливать каждую атаку игрока.
var utilityStats = map[string][2]string{
	"marked_enemies_leech_physical_attack_damage_taken_as_mana_to_you_permyriad": {"MarkManaLeech", modifier.Base},
	"marked_enemies_leech_physical_attack_damage_taken_as_life_to_you_permyriad": {"MarkLifeLeech", modifier.Base},
	"remnant_pickup_range_+%":                                {"RemnantPickupRange", modifier.Increase},
	"remnant_effect_+%":                                      {"RemnantEffect", modifier.Increase},
	"chance_%_to_create_additional_remnant":                  {"RemnantExtraChance", modifier.Base},
	"remnant_delay_X_ms":                                     {"RemnantDelayMS", modifier.Base},
	"marked_enemy_armour_break_taken_+%":                     {"MarkedArmourBreak", modifier.Increase},
	"support_vitality_life_regeneration_rate_per_minute_%":   {"LifeRegenPct", modifier.Base},
	"support_enter_shadow_gain_darkness_on_entering_stealth": {"DarknessOnStealth", modifier.Base},
	"blind_effect_+%":                                        {"BlindEffect", modifier.Increase},
	"support_cannibalism_recover_%_maximum_life_on_kill":     {"LifeOnKillPct", modifier.Base},
	"support_herbalism_life_recovery_+%_from_life_flasks":    {"LifeFlaskRecovery", modifier.Increase},
	"support_thorns_spirit_cost_thorns_damage_+%":            {"ThornsDamage", modifier.Increase},
	"support_precision_accuracy_rating_+%":                   {"Accuracy", modifier.Increase},
	"support_clarity_mana_regeneration_rate_+%":              {"ManaRegenRate", modifier.Increase},
	"support_shade_maximum_life_+%_final":                    {"ShadeLife", modifier.More},
	"support_shade_all_elemental_resistance_%":               {"ShadeElementalResistance", modifier.Base},
	"support_more_duration_skill_effect_duration_+%_final":   {"SkillDuration", modifier.More},
	"support_cooldown_reduction_cooldown_recovery_+%":        {"CooldownRecovery", modifier.Increase},
}

func (c *Calculator) utilitySupports(m build.Model, r *calculation.Result, gems []build.Gem, index int, action string) modifier.List {
	used := map[string]bool{}
	var mods modifier.List
	for j, g := range gems[1:] {
		if !g.Enabled {
			continue
		}
		source := gemSource(index, j+2, g)
		rule, reason := c.supportRule(gems, g.ID, used)
		if reason != "" || rule.Costs[g.Level] <= 0 {
			warn(r, source, g.Name+" — поддержка не применена. "+reason)
			continue
		}
		used[c.family(g.ID)] = true
		if costsMana(action) {
			mods.Add("ManaCost", modifier.More, float64(rule.Costs[g.Level])-100, source)
		}
		supportQuality(r, g, source)
		if !applyUtilityGem(m, r, &mods, action, g, source) {
			warn(r, source, "Не учтено действие поддержки "+g.ID)
		}
	}
	return mods
}

func applyUtilityGem(m build.Model, r *calculation.Result, mods *modifier.List, action string, g build.Gem, source string) bool {
	return utilityEvent(m, r, mods, action, g, source) || reservationSupport(m, r, g.ID, source) || applyUtilitySupport(r, mods, g.ID, action, source)
}

func applyUtilitySupport(r *calculation.Result, local *modifier.List, id, action, source string) bool {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 || len(chains[0].Root.Parts) != 1 {
		return false
	}
	p := chains[0].Root.Parts[0]
	if remnantFlags(r, p, action, source) {
		return true
	}
	if field, ok := curseFields[action]; ok {
		return curseSupport(local, field, chains[0].Root.ID, p, source)
	}
	if action == "FreezingMarkPlayer" && len(p.Stats) == 1 && p.Stats["support_inspiration_cost_+%_final"] != 0 {
		local.Add("SkillCost", modifier.More, p.Stats["support_inspiration_cost_+%_final"], source)
		return true
	}
	if action == "FreezingMarkPlayer" && len(p.Flags) > 0 {
		return markTrigger(local, chains[0], source)
	}
	return applyUtilityPart(r, local, chains[0], action, source)
}

func applyUtilityPart(r *calculation.Result, local *modifier.List, chain clientmeta.Chain, action, source string) bool {
	p := chain.Root.Parts[0]
	simple := len(chain.Linked) == 0 && !chain.Unused
	switch action {
	case plagueHerald, decayHerald, "HeraldOfBloodPlayer", queenHeraldAction:
		return simple && heraldUtilitySupport(r, local, p, action, source)
	case queenProcessionAction:
		return simple && pureSkillAreaSupport(local, p, source) || addUtilityStats(r, local, p, action, source)
	case consecrateAction:
		return simple && consecrateSupport(local, p, source) || addUtilityStats(r, local, p, action, source)
	}
	if action == "ShroudPlayer" && shroudCooldownSupport(p) {
		local.Add("DoubleCooldownUses", modifier.Base, 1, source)
		local.Add("CooldownRecovery", modifier.More, p.Stats["base_cooldown_speed_+%_final"], source)
		return true
	}
	return addUtilityStats(r, local, p, action, source)
}

func shroudCooldownSupport(p clientmeta.Part) bool {
	return p.Has("support_double_number_of_cooldown_uses") && len(p.Flags) == 1 && len(p.Stats) == 1 && p.Stats["base_cooldown_speed_+%_final"] < 0
}

func acceptsUtilityStat(action, key string) bool {
	switch {
	case key == "":
		return false
	case strings.HasPrefix(key, "Remnant"):
		return action == "LifeRemnantsPlayer" || action == "ScrapCollectorPlayer"
	case key == "MarkedArmourBreak" || key == "MarkManaLeech" || key == "MarkLifeLeech":
		return action == "FreezingMarkPlayer"
	case action == "FreezingMarkPlayer" && key == "SkillDuration":
		return true
	case key == "CooldownRecovery" && (action == "BlinkReservationPlayer" || action == "TimeOfNeedPlayer" || action == queenProcessionAction):
		return true
	default:
		return globalUtility(key) || action == "ShroudPlayer" || action == "ScapegoatPlayer"
	}
}

func addUtilityStats(r *calculation.Result, local *modifier.List, p clientmeta.Part, action, source string) bool {
	if len(p.Stats) == 0 || len(p.Flags) > 0 {
		return false
	}
	for k := range p.Stats {
		if !acceptsUtilityStat(action, utilityStats[k][0]) {
			return false
		}
	}
	for _, k := range slices.Sorted(maps.Keys(p.Stats)) {
		v := p.Stats[k]
		rule := utilityStats[k]
		out := local
		if rule[0] == "LifeRegenPct" {
			v /= 60
		}
		if globalUtility(rule[0]) {
			out = &r.Modifiers
		}
		out.Add(rule[0], rule[1], v, source)
	}
	return true
}

func costsMana(action string) bool {
	_, curse := curseFields[action]
	return curse || action == "FreezingMarkPlayer"
}
