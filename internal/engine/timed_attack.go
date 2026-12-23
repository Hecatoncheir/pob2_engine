package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func channelStats(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action) {
	p := a.Parts[0]
	s := r.Stats
	s["ChannelLevel"] = float64(g.Level)
	s["ChannelSpeedFactor"] = 1 + clientmeta.Level(g.ID, g.Level).Speed/100
	s["ChannelMinSeconds"] = p.Stats["base_minimum_channel_time_ms"] / 1000
	s["ChannelHeldSeconds"] = configured(m, "supportChannelSeconds", 0)
	s["ChannelBaseManaPerMinute"] = clientmeta.ManaPerMinute(a.ID, g.Level)
}

func channelRage(g build.Gem, a clientmeta.Action) (perSecond, freeSeconds float64) {
	const key = "channelled_skill_suppress_ongoing_rage_cost_for_first_X_ms"
	free := a.Parts[0].Value(g.Level, key) + a.QualityBonus(g.Quality, key)
	return a.Timing(g.Level).Cost["RagePerMinute"] / 60, free / 1000
}

// Сценарий задаёт, попал ли игрок в окно идеального выпуска.
func prepareTimedWindow(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	s := r.Stats
	channelStats(m, r, g, a)
	window := configured(m, "perfectWindowMS", a.Parts[0].Stats["perfect_strike_timing_window_base_ms"])
	quality := a.QualityBonus(g.Quality, "perfect_timing_window_ms_+%")
	r.Modifiers.Add("PerfectWindow", modifier.Increase, quality, source)
	scale := r.Modifiers.Resolve("PerfectWindow", nil).Apply(1, modifier.Exact)
	s["PerfectWindowMultiplier"] = scale
	s["PerfectWindowMS"] = window * scale
	if m.Config["perfectTiming"].Value == "true" && s["PerfectWindowMS"] > 0 {
		s["PerfectRelease"] = 1
	}
}

func timedAttack(m build.Model, r *calculation.Result, g build.Gem, action clientmeta.Attack, source string) clientmeta.Attack {
	a := clientmeta.Actions(g.ID)[0].Root
	s := r.Stats
	prepareTimedWindow(m, r, g, a, source)
	assumption(r, source+".timing", "Идеальный момент задаётся в условиях. Без указанной длительности поддержания используется время атаки с учётом скорости оружия. Затраты удержания списываются в начале применения.")
	switch a.ID {
	case "SnipePlayer":
		r.Modifiers.Add("CannotFreeze", modifier.Base, 1, source)
		s["CannotFreeze"] = 1
		bonus := a.QualityBonus(g.Quality, "active_skill_base_area_of_effect_radius")
		s["SnipeRadiusMetres"] = (a.Parts[1].Stats["active_skill_base_area_of_effect_radius"] + bonus) / 10
		s["SnipeFrozenRadiusMetres"] = (a.Parts[2].Stats["active_skill_base_area_of_effect_radius"] + bonus) / 10
	case "PerfectStrikePlayer":
		r.Modifiers.Add("IgniteChance", modifier.More, a.QualityBonus(g.Quality, "active_skill_ignite_chance_+%_final"), source)
		if s["PerfectRelease"] > 0 {
			action = perfectPart(action, a.Parts[1], g.Level)
		}
		assumption(r, source+".wave", "На цели учитывается одна часть удара. В идеальный момент берётся урон волны.")
	case "GatheringStormPlayer":
		if s["PerfectRelease"] > 0 {
			action = perfectPart(action, a.Parts[1], g.Level)
		}
		assumption(r, source+".dash", "Рывок наносит одно попадание по цели. Одна дополнительная ударная волна учитывается при прохождении сквозь соседнего врага. При разрушении активного колокола возникает усиленная волна.")
	}
	return action
}

func perfectPart(a clientmeta.Attack, part clientmeta.Part, level int) clientmeta.Attack {
	a.Damage = map[int]int{level: int(part.Damage[level])}
	a.Conversion = part.Stats["active_skill_base_physical_damage_%_to_convert_to_"+a.Element]
	return a
}

func pairedStrike(main, off weaponStats, r *calculation.Result, source string, g build.Gem) *weaponStats {
	p := clientmeta.Actions(g.ID)[0].Root.Parts[0]
	r.Modifiers.Add("Damage.attack", modifier.More, p.Stats["active_skill_damage_+%_final_while_dual_wielding"], source)
	assumption(r, source+".paired", "Урон двух булав объединён в одно попадание. Используется среднее время атаки и средний базовый шанс критического удара.")
	return &weaponStats{Min: main.Min + off.Min, Max: main.Max + off.Max, Speed: 2 / (1/main.Speed + 1/off.Speed), Crit: (main.Crit + off.Crit) / 2}
}

// В таблицах ManaPerMinute означает расход за минуту удержания. У этих
// атак модификаторы скорости меняют также расход за единицу времени.
func finishChannelCost(r *calculation.Result, rate float64) float64 {
	s := r.Stats
	if s["WorldcutterStages"] > 0 && rate > 0 {
		return worldcutterRate(s, rate)
	}
	if s["PerfectDrawSeconds"] > 0 {
		return 1 / s["PerfectDrawSeconds"]
	}
	if s["ChannelLevel"] == 0 || rate <= 0 {
		return rate
	}
	if s["ChannelBaseManaPerMinute"] <= 0 || s["ChannelSpeedFactor"] <= 0 {
		warn(r, "rotation.channel", "Не найдены затраты поддержания этого уровня.")
		return rate
	}
	held := s["ChannelHeldSeconds"]
	if held <= 0 {
		held = 1 / rate
	}
	held = max(held, s["ChannelMinSeconds"])
	s["ChannelHeldSeconds"] = held
	scaled := channelManaRate(s, rate)
	s["ChannelManaPerSecond"] = scaled
	base := scaled * held
	s["BaseManaCost"] = base
	s["ManaCost"] = math.Floor(base)
	finalSkillCosts(r)
	if r.Modifiers.Resolve("NoManaCost", nil).Known {
		s["ManaCost"] = 0
	}
	return 1 / (held + s["ChannelEndSeconds"])
}

func chooseTimedPart(m build.Model, r *calculation.Result, g build.Gem, action clientmeta.Attack, source string) clientmeta.Attack {
	if clientmeta.TimedWeapon(action.Effect) != "" {
		return timedAttack(m, r, g, action, source)
	}
	if action.Effect == "TempestBellSlamPlayer" {
		bellStats(r, g)
	}
	return action
}

func canPairStrike(main, off equipment, skill string) bool {
	if basicWeapon(main, "/OneHandSwords/") && basicWeapon(off, "/OneHandSwords/") {
		actions := clientmeta.Actions(skill)
		if len(actions) == 0 {
			return false
		}
		root := actions[0].Root
		return swordStrike(root.ID) && len(root.Parts) > 0 && root.Parts[0].Has("display_skill_hits_with_both_weapons_when_dual_wielding")
	}
	return pairedHammer(skill) && main.matchesWeapon("mace") && off.matchesWeapon("mace") && strings.Contains(main.definition.ID, "/OneHandMaces/") && strings.Contains(off.definition.ID, "/OneHandMaces/")
}

func channelManaRate(s map[string]float64, rate float64) float64 {
	base := s["ChannelBaseManaPerMinute"] / 60
	if s["ShieldCharge"] > 0 || s["SuperchargedSlamStageLimit"] > 0 {
		return base
	}
	return base * rate * s["AttackSeconds"] / s["ChannelSpeedFactor"]
}
