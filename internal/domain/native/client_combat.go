package native

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Строки с несколькими параметрами принимаются только целиком.
// В частности, верхний предел нельзя сложить с бонусом за одну цель.
func (n *Node) compoundEffect(stats map[string]int, source string, flags Conditions, mods *modifier.List) bool {
	for _, rule := range compoundRules {
		if len(stats) != len(rule) {
			continue
		}
		if !rule.matches(stats) {
			continue
		}
		for _, field := range rule {
			if n.clientActive(flags, field.when) {
				mods.Add(field.stat, modifier.Base, float64(stats[field.id])*field.factor, source)
			}
		}
		return true
	}
	return false
}

type compoundRule []struct {
	id, stat, when string
	factor         float64
}

func (rule compoundRule) matches(stats map[string]int) bool {
	for _, field := range rule {
		if _, ok := stats[field.id]; !ok {
			return false
		}
	}
	return true
}

var compoundRules = []compoundRule{
	{
		{"attack_minimum_added_lightning_damage", "AddedMin.lightning", "", 1},
		{"attack_maximum_added_lightning_damage", "AddedMax.lightning", "", 1},
	},
	{
		{"immune_to_chill_if_majority_blue_supports_socketed", "ChillImmune", "majorityBlue", 1},
		{"immune_to_ignite_if_majority_red_supports_socketed", "IgniteImmune", "majorityRed", 1},
		{"immune_to_shock_if_majority_green_supports_socketed", "ShockImmune", "majorityGreen", 1},
	},
	{
		{"skill_consume_bones_buff_to_gain_critical_strike_chance_+%", "DefilerCrit", "boneSkill spellSkill defiler", 1},
		{"skill_has_consumed_bones_buff_for_critical_strike_chance_+%", "ConsumeDefiler", "boneSkill spellSkill defiler", 1},
	},
	{
		{"sword_notable_area_of_effect_+%_per_enemy_killed_recently_with_cap", "SwordAreaPerKill", "sword", 1},
		{"sword_notable_area_of_effect_+%_per_enemy_killed_recently_cap", "SwordAreaPerKillCap", "sword", 1},
	},
	{
		{"sword_notable_attack_speed_+%_per_enemy_killed_recently_with_cap", "SwordSpeedPerKill", "sword", 1},
		{"sword_notable_attack_speed_+%_per_enemy_killed_recently_cap", "SwordSpeedPerKillCap", "sword", 1},
	},
	{
		{"necrosectomy_passive_impale_magnitude_+%_per_necrotic_poison_on_target_up_to_cap", "ImpalePerPoison", "", 1},
		{"necrosectomy_passive_impale_magnitude_+%_per_necrotic_poison_on_target_cap", "ImpalePerPoisonCap", "", 1},
	},
	{
		{"ascendancy_bear_companion_life_regeneration_rate_per_minute_%", "LifeRegenPct", "bearNearby", 1.0 / 60},
		{"ascendancy_bear_companion_takes_%_damage_before_you", "CompanionIntercept", "bearNearby", 1},
	},
	{
		{"chayulas_teachings_%_damage_to_gain_as_chaos", "TrainingChaos", "", 1},
		{"maximum_chayulas_teachings", "TrainingLimit", "", 1},
		{"melee_attack_hits_grant_your_clone_chayulas_teachings", "TrainingPerHit", "meleeSkill", 1},
	},
	{
		{"offering_skill_target_cullable_enemies_instead", "OfferingCull", "hasOfferingSource", 1},
		{"offering_skills_show_cull_range", "CullRange", "hasOfferingSource", 1},
	},
}

func (d SkillDamage) passiveDamage(p *Contribution, rate float64) {
	base := func(k string) float64 { return d.Mods.Resolve(k, nil).Base }
	rules := clientmeta.Ailments()
	if base("ElectrocuteShock") > 0 && d.Stats["ElectrocutedTarget"] > 0 {
		p.Shock = max(p.Shock, d.scale("ShockMagnitude", rules.ShockPct))
	}
	p.Taken = base("TargetTaken")
	p.AddedWither = min(1, base("WitherOnHit")/100) * rate * 4
	if pct := base("WitherTouchChance"); pct > 0 && d.Target.Threshold > 0 {
		perHit := pct * d.Stats["ChaosAverage"] * d.mitigation("Chaos", true) / d.Target.Threshold / 100
		if base("WitherRollover") == 0 {
			perHit = min(1, perHit)
		}
		p.AddedWither += rate * perHit * base("WitherTouchMS") / 1000
	}
	p.EntryWither = base("EntryWitherStack")
	p.WitherEffect = d.Mods.Resolve("WitheredMagnitude", nil).Increased
	if base("WitherHitsOnly") > 0 {
		p.Bleed, p.Poison, p.Ignite, p.Dot = 0, 0, 0, 0
		p.ChaosHitsOnly = d.Stats["ChaosAverage"] * rate * d.mitigation("Chaos", true)
	}
	if base("Haunted") > 0 {
		p.Ignite *= 1.1
		p.Bleed *= 1.1
		p.Poison *= 1.1
	}
}

func (r *Result) defenceCounters() {
	if n := r.Modifiers.Resolve("NearbyTotems", nil).Base; n > 0 {
		r.derive("DefencePerTotem", "Armour", modifier.Increase, n)
		r.derive("DefencePerTotem", "Evasion", modifier.Increase, n)
	}
	r.derive("ArmourFromRequirements", "Armour", modifier.Base, math.Floor(r.Modifiers.Resolve("EquippedStrengthRequirement", nil).Base)/100)
}
