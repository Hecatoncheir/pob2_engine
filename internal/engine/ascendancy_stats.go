package engine

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

//go:embed ascendancy_stats.json
var ascendancyData []byte

type extraStats struct {
	Stonefist       map[string][]stonefistRange
	Quality, Bonded map[string]map[string]float64
}

var ascendancyStats = func() extraStats {
	var v extraStats
	if err := json.Unmarshal(ascendancyData, &v); err != nil {
		panic(err)
	}
	return v
}()

type bonusRule struct{ stat, kind string }

var bondedRules = map[string]bonusRule{
	"base_ignite_effect_+%":                   {"IgniteMagnitude", modifier.Increase},
	"hit_damage_freeze_multiplier_+%":         {"FreezeBuildup", modifier.Increase},
	"shock_effect_+%":                         {"ShockMagnitude", modifier.Increase},
	"hit_damage_immobilisation_multiplier_+%": {"ImmobilisationBuildup", modifier.Increase},
	"maximum_life_+%":                         {"Life", modifier.Increase},
	"maximum_mana_+%":                         {"Mana", modifier.Increase},
	"base_mana_cost_efficiency_+%":            {"ManaCostEfficiency", modifier.Increase},
	"base_critical_strike_multiplier_+":       {"CritBonus", modifier.Base},
}

func bondedRunes(r *calculation.Result, s runeSockets, source string) {
	for i, id := range s.selected {
		bonus := ascendancyStats.Bonded[fmt.Sprintf("%s.%d", id, s.category)]
		if bonus == nil {
			bonus = ascendancyStats.Bonded[id+".0"]
		}
		key := fmt.Sprintf("%s.rune.%d.bonded", source, i+1)
		for _, k := range slices.Sorted(maps.Keys(bonus)) {
			if !addBonded(r, key, k, bonus[k]) {
				warn(r, key, fmt.Sprintf("Не учтено связанное свойство руны %s — %s (%g).", id, k, bonus[k]))
				continue
			}
			r.Stats["BondedModifiers"]++
		}
	}
}

func addBonded(r *calculation.Result, source, key string, amount float64) bool {
	if rule, ok := bondedRules[key]; ok {
		r.Modifiers.Add(rule.stat, rule.kind, amount, source)
		return true
	}
	basic, known := runeRules[key]
	if !known || strings.HasPrefix(key, "local_") {
		return false
	}
	kind := modifier.Base
	if strings.HasSuffix(key, "_+%") {
		kind = modifier.Increase
	}
	for _, stat := range strings.Fields(basic.stat) {
		r.Modifiers.Add(stat, kind, amount/basic.divide, source)
	}
	return true
}

var advancedRules = map[string]bonusRule{
	"active_skill_critical_strike_chance_+%_final": {"CritChance", modifier.More},
	"slam_aftershock_chance_%":                     {"AftershockChance", modifier.Base},
	"active_skill_area_of_effect_+%_final":         {"SkillArea", modifier.More},
	"base_cooldown_speed_+%":                       {"CooldownRecovery", modifier.Increase},
	"active_skill_physical_damage_+%_final":        {"Damage.physical", modifier.More},
	"active_skill_fire_damage_+%_final":            {"Damage.fire", modifier.More},
	"active_skill_cold_damage_+%_final":            {"Damage.cold", modifier.More},
	"active_skill_lightning_damage_+%_final":       {"Damage.lightning", modifier.More},
	"active_skill_chaos_damage_+%_final":           {"Damage.chaos", modifier.More},
	"active_skill_quality_duration_+%_final":       {"SkillDuration", modifier.More},
	"base_skill_effect_duration":                   {"DurationMs", modifier.Base},
	"base_number_of_projectiles":                   {"AdditionalProjectiles", modifier.Base},
	"base_number_of_totems_allowed":                {"TotemLimit", modifier.Base},
	"base_reservation_efficiency_+%":               {"SpiritEfficiency", modifier.Increase},
}

// Отдельная шкала дополняет штатное качество активного камня.
// Умения с несколькими действиями не должны получать эффект дважды.
func advancedQuality(m build.Model, r *calculation.Result) {
	g := primaryGem(m)
	if g.Quality <= 0 || !r.Modifiers.Resolve("AdvancedQuality", nil).Known {
		return
	}
	actions := clientmeta.Actions(g.ID)
	if len(actions) == 0 {
		warn(r, "tree.quality", "Не найдено действие камня для дополнительного качества.")
		return
	}
	values := ascendancyStats.Quality[actions[0].Root.ID]
	for _, k := range slices.Sorted(maps.Keys(values)) {
		amount := math.Trunc(values[k] * float64(g.Quality) / 1000)
		if amount == 0 {
			continue
		}
		if k == "spell_skill_%_chance_to_fire_8_additional_projectiles_in_nova" {
			r.Stats["ProjectileNovaChance"] = min(100, amount)
			r.Stats["ExpectedNovaProjectiles"] = 8 * min(1, amount/100)
			assumption(r, "tree.quality", "Дополнительные снаряды выпускаются по кругу. Они не гарантируют повторное попадание в ту же цель.")
			continue
		}
		if rule, ok := advancedRules[k]; ok {
			r.Modifiers.Add(rule.stat, rule.kind, amount, "tree.quality")
			continue
		}
		warn(r, "tree.quality", fmt.Sprintf("Не учтён дополнительный эффект качества %s (%g).", k, amount))
	}
}
