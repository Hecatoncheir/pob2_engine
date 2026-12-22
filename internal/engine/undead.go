package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func undeadBase(r *calculation.Result, g build.Gem, source string) bool {
	p := clientmeta.UndeadFor(g.ID)
	if p.Variety == "" {
		return false
	}
	a := clientmeta.Actions(g.ID)[0].Root
	s := r.Stats
	s["MinionBaseCritChance"] = p.CritPct
	switch g.ID {
	case clientmeta.HuskGem:
		v := a.Parts[0].Stats
		s["BaseDuration"] = (v["base_skill_effect_duration"] + r.Modifiers.Resolve("DurationMs", nil).Base) / 1000
		limit := "base_number_of_husks_allowed"
		s["HuskLimit"] = math.Floor(v[limit] + a.QualityBonus(g.Quality, limit) + r.Modifiers.Resolve("TemporaryMinionLimit", nil).Base)
		s["HuskDecay"] = v["zombie_base_decay_rate_permyriad"] / 10000
		s["HuskDecayFactor"] = 1 + v["zombie_decay_rate_increase_+%_final"]/100
		s["SummonSeconds"] /= max(.01, r.Modifiers.Resolve("CastSpeed", nil).Apply(1, modifier.Exact))
	case clientmeta.ClericGem:
		s["ClericImmunitySeconds"] = a.QualityBonus(g.Quality, "skeletal_cleric_revived_skeletons_immune_for_X_ms") / 1000
		s["ClericLifePerSecond"] = clientmeta.ClericHealing(g.Level)
	case clientmeta.BruteGem:
		bonus := a.QualityBonus(g.Quality, "active_skill_minion_hit_damage_stun_multiplier_+%_final")
		r.Modifiers.Add("MinionStunBuildup", modifier.More, bonus, source+".quality")
	}
	return true
}

func (g *damageGroup) undeadLife(m build.Model, level int) {
	if g.id == "Metadata/Items/Gems/SkillGemSkeletalWarriorWeaponSkill" && m.Config["minionLifeBase"].Value != "" {
		g.damage.Stats["MinionMaximumLife"] = g.damage.Mods.Resolve("MinionLife", nil).Apply(configured(m, "minionLifeBase", 0), modifier.Floor)
		return
	}
	profile := clientmeta.UndeadFor(g.id)
	if profile.LifePct == 0 {
		return
	}
	base := math.Floor(clientmeta.AllyLife(level) * profile.LifePct / 100)
	life := configured(m, "minionLifeBase", base)
	g.damage.Stats["MinionMaximumLife"] = g.damage.Mods.Resolve("MinionLife", nil).Apply(life, modifier.Floor)
}

// Внутри секунды скорость потери постоянна, каждый следующий интервал
// начинается с нового множителя. Момент гибели может быть дробным.
func huskDeath(duration, loss, growth, external float64) float64 {
	left := 1.
	for at := 0.; at < duration; at++ {
		rate := loss + external
		if rate > 0 && left <= rate {
			return min(duration, at+left/rate)
		}
		left = min(1, left-rate)
		loss *= growth
	}
	return duration
}

func (g *damageGroup) prepareHusk(m build.Model, r *calculation.Result) {
	s := g.damage.Stats
	life := s["MinionMaximumLife"]
	net := configured(m, "minionLossPerSecond", 0)/max(1, life) - g.bonus("MinionLifeRegenPct")/100
	s["MinionLifetime"] = huskDeath(s["MinionLifetime"], s["HuskDecay"], s["HuskDecayFactor"], net)
	cloud := clientmeta.UndeadFor(g.id).Command.Stats
	base := life * cloud["triggered_poison_cloud_base_chaos_damage_%_of_minion_maximum_life"] / 100
	ail := clientmeta.Ailments()
	s["HuskPoisonDPS"] = g.damage.Mods.Resolve("MinionDamage", nil).Apply(base, modifier.Exact) * ail.PoisonPct / 100 * (1 - g.damage.Target.Resist["Chaos"]/100)
	s["HuskGroundSeconds"] = cloud["base_skill_effect_duration"] / 1000
	s["HuskRadiusMetres"] = cloud["active_skill_base_area_of_effect_radius"] / 10
	growth := cloud["active_skill_ground_effect_radius_+%_final_per_second"]
	cap := cloud["active_skill_ground_effect_radius_+%_final_per_second_max"]
	s["HuskMaxRadiusMetres"] = s["HuskRadiusMetres"] * (1 + min(cap, growth*s["HuskGroundSeconds"])/100)
	assumption(r, fmt.Sprintf("gem.%d.husk", g.index), "Распад оболочки ускоряется с каждой полной секундой. Цель остаётся на отравленной земле, яд от пересекающихся областей обновляется.")
}

// Области от одной группы равносильны. Перекрытие продлевает яд.
func (g *damageGroup) huskGround(at, seconds float64) {
	s := g.damage.Stats
	if s["HuskGroundSeconds"] <= 0 || at > seconds+timeEpsilon {
		return
	}
	s["HuskDeaths"]++
	end := min(seconds, at+s["HuskGroundSeconds"])
	s["HuskGroundActiveSeconds"] += max(0, end-max(at, s["HuskGroundEnd"]))
	s["HuskGroundEnd"] = end
	until := min(seconds, end+clientmeta.Ailments().PoisonSeconds)
	s["HuskPoisonSeconds"] += max(0, until-max(at, s["HuskPoisonEnd"]))
	s["HuskPoisonEnd"] = until
}

func (g *damageGroup) undeadContribution(s map[string]float64, p *native.Contribution) {
	stats := g.damage.Stats
	prefix := fmt.Sprintf("Group%d", g.index)
	switch g.id {
	case clientmeta.HuskGem:
		p.Poison = stats["HuskPoisonDPS"] * stats["HuskPoisonSeconds"] / max(timeEpsilon, s["RotationSeconds"])
		s[prefix+"HuskPoisonDPS"] = p.Poison
		for _, k := range []string{"HuskLimit", "HuskDeaths", "HuskGroundActiveSeconds", "HuskPoisonSeconds", "MinionLifetime", "MinionMaximumLife"} {
			s[prefix+k] = stats[k]
		}
	case clientmeta.BruteGem:
		// Удары ближнего боя и физическая часть получают независимые множители.
		physical := p.Parts.Physical()
		gain := 1.5 * (p.Hits + .5*physical)
		rate := g.damage.Mods.Resolve("MinionStunBuildup", nil).Apply(gain, modifier.Exact)
		s["RotationHeavyStunPerSecond"] += rate
		s[prefix+"HeavyStunPerSecond"] += rate
		if g.roar != nil {
			g.roar.apply(s, p)
		}
	}
}
