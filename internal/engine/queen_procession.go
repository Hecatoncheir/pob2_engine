package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const queenProcessionAction = "QueensProcessionReservationPlayer"

func applyQueenProcession(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	nodes, _ := activeNodes(m)
	if !slices.Contains(nodes, 38813) {
		warn(r, source, "Для «Процессии царицы» нужен узел восхождения «Служение Хозяину».")
		return
	}
	p := a.Parts[0]
	s := r.Stats
	s["QueenProcessionAttackDamagePct"] = p.Damage[g.Level] / 100
	s["QueenProcessionSelfHitMin"] = p.Value(g.Level, "active_skill_minimum_physical_self_damage_to_take")
	s["QueenProcessionSelfHitMax"] = p.Value(g.Level, "active_skill_maximum_physical_self_damage_to_take")
	s["QueenProcessionSelfStunMorePct"] = p.Stats["locust_dash_self_hit_stun_multiplier_+%_final"]
	s["QueenProcessionImpalesPerHit"] = p.Stats["inflict_impale_X_times_on_hit"]
	s["QueenProcessionImpaleMorePct"] = p.Stats["active_skill_impale_magnitude_+%_final"]
	s["QueenProcessionStackLimit"] = p.Stats["maximum_locust_stacks"]
	s["QueenProcessionStackDamageMorePct"] = p.Stats["locust_dash_damage_+%_final_per_stack"]
	s["QueenProcessionStackLingerSeconds"] = p.Stats["active_skill_heavy_stun_decay_after_action_delay_ms"] / 1000

	mods := append(utilityModifiers(r), local...)
	area := mods.Resolve("SkillArea", nil).Apply(1, modifier.Exact)
	s["QueenProcessionRadius"] = p.Stats["active_skill_base_area_of_effect_radius"] * math.Sqrt(max(0, area))
	speed := mods.Resolve("CooldownRecovery", nil)
	speed.Increased += a.QualityBonus(g.Quality, "base_cooldown_speed_+%")
	if rate := speed.Apply(1, modifier.Exact); rate > 0 {
		s["QueenProcessionPulseSeconds"] = p.Stats["base_cooldown_modifiable_repeat_interval_ms"] / 1000 / rate
	}
	queenProcessionContact(m, r)
	warn(r, source, "Показаны интервал импульсов при спринте и сырой урон по себе при попадании. Базовый урон по цели, накопление оглушения, прерывание спринта и применение эффектов в ротации требуют проверки.")
}

func queenProcessionContact(m build.Model, r *calculation.Result) {
	s := r.Stats
	if m.Config["sprinting"].Value != "true" || s["QueenProcessionPulseSeconds"] <= 0 {
		return
	}
	distance := configured(m, "enemyDistance", -1)
	if distance < 0 {
		missing(r, "enemyDistance", "Укажите расстояние до цели для числа импульсов «Процессии царицы» в пределах роя.")
		return
	}
	if distance <= s["QueenProcessionRadius"]/10+timeEpsilon {
		seconds := max(0, configured(m, "rotationSeconds", 10))
		s["QueenProcessionPulseCapacity"] = math.Floor((seconds + timeEpsilon) / s["QueenProcessionPulseSeconds"])
	}
}
