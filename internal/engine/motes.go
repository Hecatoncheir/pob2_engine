package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const barrierGem = "Metadata/Items/Gems/SkillGemAscendancyVirtuousBarrier"

// В описании virtuous_barrier.csd базовый предел задан параметром
// skill_specific_stat_description_mode. Умения с одной характеристикой дают две частицы.
func moteLimits(groups []build.Group, base float64) [3]float64 {
	limits := [3]float64{base, base, base}
	for _, group := range groups {
		if !group.Enabled {
			continue
		}
		for _, gem := range group.Gems {
			if !gem.Enabled || gem.ID == barrierGem {
				continue
			}
			addMoteCapacity(&limits, clientmeta.SkillAttributes(gem.ID))
		}
	}
	return limits
}

func addMoteCapacity(limits *[3]float64, attributes [3]int) {
	for i, n := range attributes {
		switch {
		case n == 100:
			limits[i] += 2
		case n > 0:
			limits[i]++
		}
	}
}

func moteCounts(m build.Model, r *calculation.Result, base float64) [3]float64 {
	values := moteLimits(m.Groups, base)
	estimated := false
	for i, key := range []string{"strengthMotes", "dexterityMotes", "intelligenceMotes"} {
		name := strings.ToUpper(key[:1]) + key[1:]
		r.Stats[name+"Max"] = values[i]
		raw := m.Config[key].Value
		if raw == "" {
			estimated = true
		} else {
			v, ok := parseNumber(raw)
			if !ok || math.Trunc(v) != v || v < 0 || v > values[i] {
				warn(r, "config."+key, "Недопустимое количество частиц. Прибавка этой характеристики пропущена.")
				v = 0
			}
			values[i] = v
		}
		r.Stats[name] = values[i]
	}
	if estimated {
		assumption(r, "barrier.motes", "Для Барьера добродетели принято максимальное число частиц, если оно не указано.")
	}
	return values
}

func barrierSkill(m build.Model, granted bool) build.Gem {
	for _, group := range m.Groups {
		if len(group.Gems) == 0 || group.Gems[0].ID != barrierGem {
			continue
		}
		granted = false
		if included(group, true) {
			return group.Gems[0]
		}
	}
	if granted {
		return build.Gem{ID: barrierGem}
	}
	return build.Gem{}
}

func addMotes(m build.Model, r *calculation.Result, gem build.Gem) {
	if m.Config["virtuousBarrier"].Value == "false" {
		return
	}
	actions := clientmeta.Actions(barrierGem)
	if len(actions) != 1 || len(actions[0].Root.Parts) == 0 {
		warn(r, "skill.VirtuousBarrier", "Нет данных для расчёта частиц Барьера добродетели.")
		return
	}
	a := actions[0].Root
	p := a.Parts[0]
	values := moteCounts(m, r, p.Stats["skill_specific_stat_description_mode"])
	if interval := p.Value(gem.Level, "base_active_skill_buff_stack_gain_frequency_ms"); interval > 0 {
		r.Stats["MoteGainInterval"] = interval / 1000
	}
	assumption(r, "barrier.motes", "Бонусы Барьера добродетели рассчитаны для этого количества частиц. Случайное получение частицы и потеря при попадании не изменяют их в ротации.")
	add := func(key, stat string, count float64) {
		stat = "gem_barrier_" + stat
		value := p.Value(gem.Level, stat) + a.QualityBonus(gem.Quality, stat)
		r.Modifiers.Add(key, modifier.Increase, value*count, "skill.VirtuousBarrier")
	}
	add("Life", "red_grants_maximum_life_+%", values[0])
	add("Evasion", "green_grants_evasion_rating_+%", values[1])
	add("Armour", "green_grants_physical_damage_reduction_rating_+%", values[1])
	add("EnergyShield", "green_grants_energy_shield_delay_-%", values[1])
	add("LifeRegenRate", "blue_grants_life_regeneration_rate_+%", values[2])
	add("ManaRegenRate", "blue_grants_mana_regeneration_rate_+%", values[2])
}
