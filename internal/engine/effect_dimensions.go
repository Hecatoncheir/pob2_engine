package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resource"
)

const (
	effectTime    = "base_skill_effect_duration"
	secondTime    = "base_secondary_skill_effect_duration"
	totemTime     = "base_totem_duration"
	durationPct   = "skill_effect_duration_+%"
	boneAfterTime = "bone_offering_after_shield_loss_buff_duration_ms"
	areaRadius    = "active_skill_base_area_of_effect_radius"
	areaIncrease  = "base_skill_area_of_effect_+%"
	areaMore      = "active_skill_area_of_effect_+%_final"
	recoveryRate  = "base_cooldown_speed_+%"
)

func effectSeconds(mods modifier.List, ms float64) float64 {
	return max(0, mods.Resolve("SkillDuration", nil).Apply(ms/1000, modifier.Exact))
}

func areaScale(mods modifier.List, inc, more float64) float64 {
	area := mods.Resolve("SkillArea", nil)
	area.Increased += inc
	area.MoreFactor *= 1 + more/100
	return math.Sqrt(max(0, area.Apply(1, modifier.Exact)))
}

func effectRecovery(mods modifier.List, a clientmeta.Action, quality int, scope modifier.Scope) float64 {
	rate := mods.Resolve("CooldownRecovery", scope)
	rate.Increased += a.QualityBonus(quality, recoveryRate)
	return rate.Apply(1, modifier.Exact)
}

// Проверяем все ненулевые свойства. Прибавка к одному действию не означает,
// что движок поддерживает остальные свойства того же камня.
func effectQuality(r *calculation.Result, g build.Gem, c clientmeta.Chain, source string) bool {
	root, known := rootEffects(r, g, c.Root, source)
	for _, a := range c.Linked {
		for key, factor := range a.Quality {
			if !qualityStat(key, factor) {
				continue
			}
			if !linkedEffect(a, key, g.Level) {
				return false
			}
			known = true
		}
	}
	return root && known
}

func qualityStat(key string, factor float64) bool {
	return key != "dummy_stat_display_nothing" && factor != 0
}

func rootEffects(r *calculation.Result, g build.Gem, a clientmeta.Action, source string) (bool, bool) {
	valid, found := true, false
	for key, factor := range a.Quality {
		if !qualityStat(key, factor) {
			continue
		}
		found = true
		if !rootEffect(r, g, a, source, key) {
			valid = false
		}
	}
	return valid, found
}

func hasPartValue(a clientmeta.Action, level int, key string) bool {
	for _, part := range a.Parts {
		if part.Value(level, key) > 0 {
			return true
		}
	}
	return false
}

func rootEffect(r *calculation.Result, g build.Gem, a clientmeta.Action, source, key string) bool {
	amount := a.QualityBonus(g.Quality, key)
	switch key {
	case "active_skill_chill_effect_+%_final", "active_skill_hit_damage_freeze_multiplier_+%_final":
		return a.ID == "GeyserPlayer"
	case "skill_wolf_pack_size", "skill_werewolf_pack_size", packLife:
		return packQuality(a.ID, key)
	case "companion_all_attributes_+%":
		return a.ID == mercenaryAction
	case "additional_all_attributes":
		return a.ID == squireAction
	case lunarCold:
		return a.ID == "WolfLunarBlessingPlayer"
	case mortarArea:
		return g.ID == mortarID
	case efficiencyQuality:
		return a.Has("HasReservation") && (g.ID == beastGem || len(resource.Reservations(g.ID)) > 0 || resource.Skill(g.ID).PerBanner > 0)
	case effectTime, secondTime, totemTime, boneAfterTime:
		if !hasPartValue(a, g.Level, key) {
			return false
		}
		r.Stats["Quality"+effectTimeMetric[key]] = amount
		return true
	case "minion_movement_speed_+%":
		if g.ID != unearthGem {
			return false
		}
		r.Modifiers.Add("MinionMovementSpeed", modifier.Increase, amount, source+".quality")
		return true
	case "base_poison_duration_+%":
		r.Modifiers.Add("PoisonDuration", modifier.Increase, amount, source+".quality")
		return true
	case durationPct:
		r.Modifiers.Add("SkillDuration", modifier.Increase, amount, source+".quality")
		r.Stats["QualityDurationPct"] = amount
		return true
	case areaIncrease:
		r.Modifiers.Add("SkillArea", modifier.Increase, amount, source+".quality")
		r.Stats["QualityAreaIncrease"] = amount
		return true
	case areaRadius:
		return partRadiusQuality(r, g, a, source, amount)
	case "ancestral_cry_duration_+%_final_per_removable_endurance_charge":
		return a.ID == "AncestralCryPlayer"
	case "machinations_area_of_effect_+%_final":
		return g.ID == detonateID
	}
	return false
}

var effectTimeMetric = map[string]string{
	effectTime: "EffectDurationMs", secondTime: "SecondaryDurationMs",
	totemTime: "TotemDurationMs", boneAfterTime: "AfterShieldMs",
}

func partRadiusQuality(r *calculation.Result, g build.Gem, a clientmeta.Action, source string, bonus float64) bool {
	index := max(1, g.StatSet) - 1
	if index >= len(a.Parts) {
		return false
	}
	base := a.Parts[index].Value(g.Level, areaRadius)
	if base == 0 {
		// Взрыв или притяжение принадлежит другой части. Радиус первого
		// попадания от этого не меняется.
		if (a.ID == "ExplosiveSpearPlayer" || a.ID == "EngagePlayer") && len(a.Parts) > 1 {
			if radius := a.Parts[1].Value(g.Level, areaRadius); radius > 0 {
				r.Stats["BaseRadiusWithQuality"] = radius + bonus
			}
		}
		return hasPartValue(a, g.Level, areaRadius)
	}
	r.Stats["BaseRadiusWithQuality"] = base + bonus
	r.Stats["QualityRadius"] = bonus
	assumption(r, source+".quality", "Радиус рассчитан в единицах клиента. Число целей и повторов от площади не выводится.")
	return true
}

func linkedEffect(a clientmeta.Action, key string, level int) bool {
	if standardGainKeys[a.ID] == key {
		return true
	}
	switch key {
	case "active_skill_impale_magnitude_+%_final":
		return a.ID == "GravenStakesPlayer"
	case "active_skill_pins_as_though_dealt_damage_+%_final":
		return a.ID == "ArtilleryBallistaProjectilePlayer"
	case "chance_%_to_create_additional_remnant":
		return a.ID == "LingeringIllusionSpawnPlayer"
	case "maximum_caltrops_allowed":
		return a.ID == "TriggeredTrailOfCaltropsPlayer"
	case "anvil_hit_limit":
		return a.ID == "MoltenForgeAnvilPlayer"
	case handCurseTime, handMarkEffect:
		return a.ID == "SupportHandOfChayulaPlayer"
	case effectTime, secondTime, areaRadius:
		return hasPartValue(a, level, key)
	case areaMore, areaIncrease:
		return hasPartValue(a, level, areaRadius) || hasPartValue(a, level, "active_skill_base_secondary_area_of_effect_radius")
	case recoveryRate:
		return a.Cooldown[level][1] > 0 || a.ID == "SupportWeaverTrapPlayer"
	}
	return false
}

// Основное умение, его дополнительные части и связанные действия имеют
// разные базы. Для площади сначала складываем прибавки, затем берём корень.
func partDimensions(r *calculation.Result, g build.Gem) {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 {
		return
	}
	c := chains[0]
	if len(c.Root.Parts) > 1 || c.Root.Quality[secondTime] != 0 || c.Root.Quality[totemTime] != 0 {
		actionDimensions(r, g, c.Root, "ChainRoot", false)
	}
	for i, a := range c.Linked {
		if len(a.Quality) > 0 {
			actionDimensions(r, g, a, fmt.Sprintf("ChainAction%d", i+1), true)
		}
	}
}

func actionDimensions(r *calculation.Result, g build.Gem, a clientmeta.Action, prefix string, linked bool) {
	inc, more := 0., 0.
	if linked {
		inc = a.QualityBonus(g.Quality, areaIncrease)
		more = a.QualityBonus(g.Quality, areaMore)
	}
	scale := areaScale(r.Modifiers, inc, more)
	for i, p := range a.Parts {
		key := fmt.Sprintf("%sPart%d", prefix, i+1)
		if base := p.Value(g.Level, areaRadius); base > 0 {
			r.Stats[key+"Radius"] = max(0, base+a.QualityBonus(g.Quality, areaRadius)) * scale
		}
		if base := p.Value(g.Level, "active_skill_base_secondary_area_of_effect_radius"); base > 0 {
			r.Stats[key+"SecondaryRadius"] = base * scale
		}
		if base := p.Value(g.Level, "active_skill_base_tertiary_area_of_effect_radius"); base > 0 {
			r.Stats[key+"TertiaryRadius"] = base * scale
		}
		partTimes(r, g, a, p, key)
	}
}

func partTimes(r *calculation.Result, g build.Gem, a clientmeta.Action, p clientmeta.Part, prefix string) {
	for k, metric := range effectTimeMetric {
		if a.Quality[k] == 0 {
			continue
		}
		if ms := p.Value(g.Level, k); ms > 0 {
			r.Stats[prefix+metric] = 1000 * effectSeconds(r.Modifiers, ms+a.QualityBonus(g.Quality, k))
		}
	}
}

// Смещение задаётся от центра конкретного взрыва, а не от персонажа.
// У баллисты область попадания и область разлёта болтов имеют разные радиусы.
func (a *actionSeries) impactRadius(s map[string]float64, action clientmeta.Action, p clientmeta.Part) {
	if action.ID == a.Root.ID {
		return
	}
	base := p.Value(a.level, areaRadius)
	if base > 0 {
		base += action.QualityBonus(a.quality, areaRadius)
	} else if action.ID == "SiegeBallistaProjectilePlayer" {
		base = p.Value(a.level, "active_skill_base_secondary_area_of_effect_radius")
	}
	if base <= 0 {
		return
	}
	scale := areaScale(a.owner.damage.Mods, action.QualityBonus(a.quality, areaIncrease), action.QualityBonus(a.quality, areaMore))
	s["ChainHitRadius"] = base * scale
}
