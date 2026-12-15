package engine

import (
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
	"ElementalWeaknessPlayer": {"all_elements_resistance_%_to_apply", []string{"Fire", "Cold", "Lightning"}},
	"HypothermiaPlayer":       {"cold_damage_resistance_%_to_apply", []string{"Cold"}},
	"FlammabilityPlayer":      {"fire_damage_resistance_%_to_apply", []string{"Fire"}},
	"ConductivityPlayer":      {"lightning_damage_resistance_%_to_apply", []string{"Lightning"}},
	"DespairPlayer":           {"chaos_damage_resistance_%_to_apply", []string{"Chaos"}},
	"VulnerabilityPlayer":     {"total_armour_-_to_grant", nil},
}

func isResistanceCurse(a clientmeta.Action) bool {
	_, ok := curseFields[a.ID]
	return a.Kind == "curse" && ok
}

// Условие «Цель проклята персонажем» соответствует уже наложенному
// проклятию. Сотворения вне окна измерения не расходуют ману в ротации.
func applyCurse(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	p, field := a.Parts[0], curseFields[a.ID]
	value := p.Value(g.Level, "base_skill_buff_"+field.key)
	if value == 0 {
		warn(r, source, "Неизвестна величина проклятия на этом уровне.")
		return
	}
	mods := append(utilityModifiers(r), local...)
	mods.Add("CurseEffect", modifier.Increase, a.QualityBonus(g.Quality, "curse_effect_+%"), source+".quality")
	effect := mods.Resolve("CurseEffect", nil).Apply(1, modifier.Exact)
	amount := rules.Number("curse_reduction", value, effect)
	base := p.Value(g.Level, "base_skill_effect_duration") / 1000
	base = mods.Resolve("CurseDuration", nil).Apply(base, modifier.Exact)
	if baseCost := clientmeta.Level(g.ID, g.Level).Mana; baseCost >= 0 {
		amount := mods.Resolve("ManaCost", nil).Apply(float64(baseCost), modifier.Exact)
		r.Stats[a.ID+"ManaCost"] = mods.Resolve("SkillCost", nil).Apply(amount, modifier.Floor)
	}
	r.Stats[a.ID+"Duration"] = mods.Resolve("SkillDuration", nil).Apply(base, modifier.Exact)
	r.Stats[a.ID+"Delay"] = p.Value(g.Level, "curse_delay_duration_ms") / 1000
	r.Stats[a.ID+"Magnitude"] = amount
	if !activeCurse(m, r, p, g.Level, source) {
		return
	}
	r.Stats["ActiveCurses"]++
	if field.elements == nil {
		r.Stats["CurseArmourReduction"] = amount
	}
	for _, element := range field.elements {
		r.Modifiers.Add("Enemy"+element+"Resist", modifier.Base, -amount, source)
	}
	assumption(r, source, "Проклятие уже наложено и действует всё время расчёта. Повторное сотворение и перемещение цели не моделируются.")
}

func activeCurse(m build.Model, r *calculation.Result, p clientmeta.Part, level int, source string) bool {
	if m.Config["enemyCursedByYou"].Value != "true" {
		diagnostic(r, "info", source, "Для применения проклятия включите условие «Цель проклята персонажем».")
		return false
	}
	limit := p.Value(level, "skill_curses_cannot_apply_to_targets_above_level")
	target := configured(m, "enemyLevel", configured(m, "areaLevel", float64(profileLevel(m))))
	if limit > 0 && target > limit {
		diagnostic(r, "info", source, "Уровень цели выше предела действия проклятия.")
		return false
	}
	if r.Stats["ActiveCurses"] >= 1+r.Modifiers.Resolve("ExtraCurse", nil).Base {
		warn(r, source, "Превышен предел проклятий. Приоритет у первых включённых групп.")
		return false
	}
	return true
}

func globalUtility(key string) bool {
	return key == "Accuracy" || key == "ManaRegenRate" || key == "LifeRegenPct"
}

func curseSupport(mods *modifier.List, p clientmeta.Part, source string) bool {
	if len(p.Stats) != 1 || len(p.Flags) != 0 || len(p.Values) != 0 || len(p.Base) != 0 {
		return false
	}
	for key, v := range p.Stats {
		switch key {
		case "support_inspiration_cost_+%_final":
			mods.Add("SkillCost", modifier.More, v, source)
		case "support_more_duration_skill_effect_duration_+%_final":
			mods.Add("SkillDuration", modifier.More, v, source)
		case "curse_effect_+%":
			mods.Add("CurseEffect", modifier.Increase, v, source)
		default:
			return false
		}
	}
	return true
}
