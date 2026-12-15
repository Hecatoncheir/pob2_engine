package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func withinPresence(m build.Model, r *calculation.Result) bool {
	radius := clientmeta.Hazards().Presence * math.Sqrt(max(0, r.Modifiers.Resolve("PresenceArea", nil).Apply(1, modifier.Exact)))
	return configured(m, "presenceDistance", configured(m, "enemyDistance", 0)) <= radius
}

func presenceBuff(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, duration float64, source string) {
	if !withinPresence(m, r) {
		return
	}
	s := r.Stats
	value := func(key string) float64 { return a.Parts[0].Value(g.Level, key) + a.QualityBonus(g.Quality, key) }
	switch a.ID {
	case "MalicePlayer":
		s["MaliceInterval"] = value("critical_chance_against_aura_apply_brittle_every_x_ms") / 1000
		s["MaliceDuration"] = duration
	case "AttritionPlayer":
		if m.Config["enemyRare"].Value != "true" && m.Config["enemyUnique"].Value != "true" {
			return
		}
		rank := 2
		if m.Config["enemyUnique"].Value == "true" {
			rank = 3
		}
		s["AttritionCullPct"] = effectiveCullThreshold(r, clientmeta.Hazards().Cull[rank], 0)
		s["AttritionLifePct"] = configured(m, "enemyLifePct", 100)
		s["AttritionStart"] = configured(m, "presenceSeconds", 0)
		s["AttritionLimit"] = value("skill_attrition_presence_max_seconds")
		s["AttritionPerSecond"] = value("skill_attrition_hit_damage_+%_final_vs_rare_or_unique_enemy_per_second_ever_in_presence_up_to_max")
		s["AttritionCullAfter"] = value("skill_attrition_culling_strike_at_x_or_more_stacks")
	case "OverwhelmingPresencePlayer":
		aura := utilityModifiers(r).Resolve("AuraMagnitude", nil)
		aura.Increased += value("aura_effect_+%")
		for _, kind := range []string{"ailment", "stun"} {
			pct := aura.Apply(value("skill_overwhelming_pressure_aura_enemy_"+kind+"_threshold_+%_final"), modifier.Exact)
			stat := map[string]string{"ailment": "EnemyAilmentThreshold", "stun": "EnemyStunThreshold"}[kind]
			r.Modifiers.Add(stat, modifier.More, pct, source)
			s[stat+"Multiplier"] = max(0, 1+pct/100)
		}
	}
}

func presenceWeakness(s map[string]float64, now, mark float64) float64 {
	if now >= 8 {
		mark = 0
	}
	interval := s["MaliceInterval"]
	if interval <= 0 {
		return mark
	}
	active := math.Floor(now/interval+timeEpsilon) - math.Floor(max(0, now-s["MaliceDuration"])/interval+timeEpsilon)
	return min(10, active+mark)
}

func (f *fight) attrition(g *damageGroup, scale float64) float64 {
	s := g.damage.Stats
	limit := s["AttritionLimit"]
	if limit <= 0 {
		return scale
	}
	stacks := min(limit, math.Floor(f.now+s["AttritionStart"]+timeEpsilon))
	if stacks >= s["AttritionCullAfter"] && s["AttritionCullAfter"] > 0 {
		s["CullThresholdPct"] = max(s["CullThresholdPct"], s["AttritionCullPct"])
		s["SupportCullLifePct"] = s["AttritionLifePct"]
	}
	s["AttritionStacks"] = stacks
	return scale * (1 + stacks*s["AttritionPerSecond"]/100)
}

func applyBarkskin(m build.Model, r *calculation.Result, duration, pct float64, source string) {
	lost := configured(m, "barkskinShieldLoss", 0)
	cap := r.Modifiers.Resolve("ItemArmour", nil).Base
	armour := min(cap, math.Floor(lost*pct/100))
	r.Stats["BarkskinWindow"] = duration
	r.Stats["BarkskinArmour"] = armour
	if armour > 0 {
		r.Modifiers.Add("Armour", modifier.Base, armour, source)
		r.Stats["ArmourBase"] += armour
		total, _ := native.ArmourAndEvasion(r.Modifiers)
		addDefence(r, "Armour", total)
	}
}

func jaggedEdges(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, mods modifier.List, source string) {
	value := func(key string) float64 { return a.Parts[0].Value(g.Level, key) + a.QualityBonus(g.Quality, key) }
	cap := value("skill_buff_grants_maximum_jagged_edges_+")
	n := min(cap, configured(m, "jaggedEdges", 0))
	r.Stats["JaggedEdges"] = n
	r.Stats["JaggedEdgeLimit"] = cap
	r.Stats["JaggedEdgeSeconds"] = mods.Resolve("SkillDuration", nil).Apply(value("skill_buff_grants_jagged_edge_base_buff_duration_ms")/1000, modifier.Exact)
	if n <= 0 || !clientmeta.HasTag(primaryGem(m).ID, "Melee") {
		return
	}
	r.Modifiers.Add("DamageMin.physical", modifier.Base, n*value("skill_buff_grants_jagged_edge_melee_attack_minimum_added_physical_damage"), source)
	r.Modifiers.Add("DamageMax.physical", modifier.Base, n*value("skill_buff_grants_jagged_edge_melee_attack_maximum_added_physical_damage"), source)
}

// Длительность состояния, полученного в заданный момент, ограничена
// ближайшим последующим импульсом. Яд и кровотечение не стихийные.
func (c clientScenario) timeOfNeed() {
	period := c.s["TimeOfNeedInterval"]
	if period <= timeEpsilon {
		return
	}
	at := c.input("incomingEffectAt")
	next := (math.Floor(at/period+timeEpsilon) + 1) * period
	if next > c.seconds+timeEpsilon {
		return
	}
	c.s["TimeOfNeedCleanseAt"] = next
	for _, name := range []string{"Ignite", "Chill", "Freeze", "Shock", "Electrocute", "Curse"} {
		for _, suffix := range []string{"Duration", "Seconds"} {
			key := "Incoming" + name + suffix
			if value := c.s[key]; value > next-at {
				c.s[key] = next - at
			}
		}
	}
	c.s["RemainingCurses"] = 0
	if c.s["SelfIgniteSeconds"] > next-at {
		c.s["SelfIgniteSeconds"] = next - at
	}
}
