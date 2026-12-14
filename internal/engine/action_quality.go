package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

var qualityByAction = map[string]struct{ stat, kind, metric string }{
	"shade_duration_+%":                     {"ShadeDuration", modifier.Increase, "QualityShadeDuration"},
	"active_skill_cast_speed_+%_final":      {"Speed.spell", modifier.More, "QualityCastSpeedMore"},
	"base_cast_speed_+%":                    {"Speed.spell", modifier.Increase, "QualityCastSpeed"},
	"base_cooldown_speed_+%":                {"CooldownRecovery", modifier.Increase, "QualityCooldownRecovery"},
	"active_skill_ignite_duration_+%_final": {"IgniteDuration", modifier.More, "QualityIgniteDuration"},
	"active_skill_area_of_effect_+%_final":  {"SkillArea", modifier.More, "QualityAreaMore"},
	"base_projectile_speed_+%":              {"ProjectileSpeed", modifier.Increase, "QualityProjectileSpeed"},
}

// Для простых прибавок берём масштаб качества непосредственно из действия
// GGG. Радиус выводится в единицах клиента без подмены его площади.
func qualityFromAction(r *calculation.Result, g build.Gem, source string) bool {
	if bladeQuality(r, g) {
		return true
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Root.Quality) != 1 {
		return false
	}
	a := chains[0].Root
	for key, scale := range a.Quality {
		value := float64(g.Quality) * scale / 1000
		if key == "active_skill_base_area_of_effect_radius" && len(a.Parts) > 0 {
			base := a.Parts[0].Stats[key]
			if base <= 0 {
				return false
			}
			r.Stats["BaseRadiusWithQuality"] = base + value
			r.Stats["QualityRadius"] = value
			assumption(r, source+".quality", "Радиус рассчитан в единицах клиента. Число целей и повторов от площади не выводится.")
			return true
		}
		effect, ok := qualityByAction[key]
		if !ok {
			return false
		}
		r.Stats[effect.metric] = value
		r.Modifiers.Add(effect.stat, effect.kind, value, source+".quality")
		return true
	}
	return false
}

func isSpellArea(id string, variant int) bool {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 {
		return false
	}
	parts := chains[0].Root.Parts
	index := max(variant, 1) - 1
	return index < len(parts) && parts[index].Has("is_area_damage")
}

func bladeQuality(r *calculation.Result, g build.Gem) bool {
	choices := clientmeta.Attacks(g.ID)
	if len(choices) == 0 || choices[0].Weapon != "dagger" {
		return false
	}
	q := clientmeta.Actions(g.ID)[0].Root.Quality
	for key, metric := range map[string]string{"active_skill_poison_effect_+%_final": "QualityPoison", "active_skill_base_all_damage_%_to_gain_as_chaos": "QualityGainChaos"} {
		if v := q[key]; v != 0 {
			r.Stats[metric] = float64(g.Quality) * v / 1000
			return true
		}
	}
	return false
}
