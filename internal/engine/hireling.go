package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"math"
)

const (
	mercenaryAction = "SummonMercenaryCompanionPlayer"
	mercenaryGem    = "Metadata/Items/Gems/SkillGemSummonMercenaryCompanion"
	squireAction    = "SquireCompanionPlayer"
	squireGem       = "Metadata/Items/Gems/SkillGemAscendancySquireCompanion"
)

// Оружие героя не заменяет экипировку спутника. Берём физическую основу
// его оружия из профиля боя, а коэффициент и скорость — из вложенной атаки.
func prepareHireling(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	q, _ := sequenceOf(g)
	q.describe(r)
	s := r.Stats
	s["CompanionGroup"] = 1
	group := m.Groups[m.MainGroup-1].Gems[1:]
	hirelingAttributes(s, g, a, m.Level, group)
	attack, ok := hirelingSkill(r, g.ID, group, source)
	if !ok {
		return
	}
	base := configured(m, "baseCompanionDamage", 0)
	seconds := configured(m, "companionAttackSeconds", 0)
	if base <= 0 || seconds <= 0 {
		missing(r, source, "Для оружия компаньона укажите базовый физический урон и время атаки.")
		return
	}
	applyHirelingSkill(m, r, attack, a.Parts[0], base, seconds, source)
}

func hirelingAttributes(s map[string]float64, g build.Gem, a clientmeta.Action, level int, gems []build.Gem) {
	p := a.Parts[0]
	if a.ID == mercenaryAction {
		s["HirelingLevel"] = p.Value(g.Level, "mercenary_companion_level")
		factor := 1 + a.QualityBonus(g.Quality, "companion_all_attributes_+%")/100
		for i, key := range []string{"base_strength", "base_dexterity", "base_intelligence"} {
			s[hirelingKeys[i]] = math.Floor(p.Value(g.Level, key) * factor)
		}
		return
	}
	s["HirelingLevel"] = float64(max(1, level-1))
	s["HirelingRecentMore"] = p.Value(g.Level, "dynamic_minion_skills_used_in_8_seconds_damage_+%_final")
	base := p.Value(g.Level, "additional_all_attributes") + a.QualityBonus(g.Quality, "additional_all_attributes")
	for _, key := range hirelingKeys {
		s[key] = base
	}
	per := p.Value(g.Level, "mercenary_companion_attributes_per_socketed_gem_of_attribute")
	squireGems(s, gems, per)
}

func squireGems(s map[string]float64, gems []build.Gem, per float64) {
	for _, gem := range gems {
		if !gem.Enabled {
			continue
		}
		for i, v := range clientmeta.SkillAttributes(gem.ID) {
			if v > 0 {
				s[hirelingKeys[i]] += per
			}
		}
	}
}

var hirelingKeys = [3]string{"HirelingStr", "HirelingDex", "HirelingInt"}

func hirelingSkill(r *calculation.Result, id string, gems []build.Gem, source string) (build.Gem, bool) {
	var selected build.Gem
	for _, gem := range gems {
		if !gem.Enabled || isSupportSlot(id, gem) {
			continue
		}
		if selected.ID != "" {
			warn(r, source, "Для компаньона учтена первая включённая атака. Чередование нескольких атак не рассчитано.")
			break
		}
		selected = gem
	}
	if selected.ID == "" {
		missing(r, source, "Добавьте в группу компаньона атаку его оружия.")
	}
	return selected, selected.ID != ""
}

func applyHirelingSkill(m build.Model, r *calculation.Result, gem build.Gem, p clientmeta.Part, base, seconds float64, source string) {
	attacks := clientmeta.Attacks(gem.ID)
	if len(attacks) != 1 || attacks[0].Damage[gem.Level] <= 0 || attacks[0].Conversion != 0 || len(attacks[0].SplitConversion) > 0 {
		warn(r, source, "У компаньона поддержан одиночный физический удар оружия. Вложенная атака требует другого профиля.")
		return
	}
	attack := attacks[0]
	if !clientmeta.BasicAttack(attack.Effect) {
		warn(r, source, "У компаньона рассчитан прямой физический удар. Особые условия, качество, повторы и вторичные эффекты вложенного умения не рассчитаны.")
	}
	lv := clientmeta.Level(gem.ID, gem.Level)
	speed := (1 + lv.Speed/100) * (1 + attack.Speed/100)
	if speed <= 0 || seconds+lv.AddedTime <= 0 {
		warn(r, source, "Недопустимая скорость атаки компаньона.")
		return
	}
	s := r.Stats
	s["PetMultiplier"] = float64(attack.Damage[gem.Level]) / 10000
	s["PetPhysical"] = base * s["PetMultiplier"]
	s["PetCrit"] = configured(m, "minionCritChance", 5)
	s["PetAttackSeconds"] = (seconds + lv.AddedTime) / speed
	s["HirelingManaBase"] = float64(lv.Mana) * (100 + p.Stats["active_skill_minion_mana_cost_+%_final"]) / 100
	s["HirelingManaCost"] = math.Floor(s["HirelingManaBase"])
	if s["HirelingManaCost"] > 0 && m.Config["companionMana"].Value == "" {
		missing(r, source, "Укажите начальную ману компаньона для оплаты вложенного умения.")
		s["PetAttackSeconds"] = 0
	}
	assumption(r, source, "Оружие компаньона задано в условиях боя. Считаем, что компаньон может носить его и применять выбранную атаку на указанном уровне.")
}

type hireling struct {
	hit                                 *damageGroup
	ignites, shocks                     remainder
	weight, remaining, last             float64
	guard, guardEnd                     float64
	mana, regen, cost, interval, recent float64
	boosted                             int
}

func newHireling(m build.Model, s map[string]float64, rate float64) *hireling {
	return &hireling{mana: configured(m, "companionMana", 0), regen: configured(m, "companionManaRegen", 0), cost: s["HirelingManaCost"], interval: 1 / rate, recent: s["HirelingRecentMore"] / 100}
}

func (h *hireling) waitMana(mana float64) float64 {
	if h.regen <= 0 || h.mana < h.cost {
		return math.Inf(1)
	}
	return (h.cost - mana) / h.regen
}

func (h *hireling) attack(p *fightingPet, seconds float64) float64 {
	h.boosted = 0
	h.last = math.Inf(-1)
	h.remaining = h.mana
	at := 0.
	for p.ordinary < eventLimit {
		if h.cost > h.remaining {
			at += h.waitMana(h.remaining)
			h.remaining = h.cost
		}
		if at+h.interval > seconds+timeEpsilon {
			break
		}
		h.complete(at)
		p.ordinary++
		at += h.interval
	}
	return float64(p.ordinary) + float64(h.boosted)*h.recent
}

func (h *hireling) report(s map[string]float64, key string, stats map[string]float64, count int) {
	s[key+"CompanionManaSpent"] = float64(count) * h.cost
	s[key+"CompanionBoosted"] = float64(h.boosted)
	for _, k := range hirelingKeys {
		s[key+k] = stats[k]
	}
	s[key+"HirelingLevel"] = stats["HirelingLevel"]
}
