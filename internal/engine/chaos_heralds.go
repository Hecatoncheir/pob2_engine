package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	poisonSpreadLimit = "skill_spreads_each_poison_X_times_across_available_targets_when_spreading_poisons"
	plagueHerald      = "HeraldOfPlaguePlayer"
	decayHerald       = "HeraldOfChayulaPlayer"
	// В таблице GGG ключ написан именно так.
	plagueHinder = "hinder_chance_%_on_spreading_poioson"
)

func isDecayHerald(a clientmeta.Chain) bool {
	return !a.Unused && len(a.Root.Parts) == 2 && a.Root.Parts[1].ID == "HeraldOfChayulaExplosionPlayer" &&
		len(a.Linked) == 1 && a.Linked[0].ID == "HeraldOfChayulaActivePlayer" && len(a.Linked[0].Parts) == 1
}

func plagueEffect(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	p := a.Parts[0]
	radius := p.Value(g.Level, "herald_of_agony_poison_spread_on_kill_radius_base_magnitude_to_grant")
	chance := p.Value(g.Level, plagueHinder) + a.QualityBonus(g.Quality, plagueHinder)
	buff := local.Resolve("HeraldBuff", nil)
	s := r.Stats
	s["PlagueSpreadRadius"] = buff.Apply(radius, modifier.Floor) * areaScale(append(utilityModifiers(r), local...), 0, 0)
	s["PlagueHinderChance"] = min(100, max(0, buff.Apply(chance, modifier.Floor)))
	kills := configured(m, "plaguePoisonedKills", 0)
	if m.Config["plaguePoisonedKills"].Value == "" && m.Config["enemyPoisoned"].Value == "true" {
		kills = configured(m, "baseKills", 0)
	}
	if m.Config["baseKills"].Value != "" {
		kills = min(kills, configured(m, "baseKills", 0))
	}
	s["PlagueSpreads"] = max(0, math.Floor(kills))
	s["PlagueSpreadLimit"] = p.Value(g.Level, poisonSpreadLimit)
	targets := s["PlagueSpreads"] * poisonTargets(m, s["PlagueSpreadLimit"])
	s["PlagueTransfers"] = targets
	s["PlagueExpectedHinders"] = targets * s["PlagueHinderChance"] / 100
	if targets > 0 {
		assumption(r, source, "Для каждого убийства учитывается отдельная группа соседей в радиусе. Число сковываний — среднее. Перенос яда не увеличивает урон по исходной цели.")
	}
}

// Для явного сценария задаётся действующий яд в момент смерти. Если его
// параметры не заданы, берём один сильнейший яд от попадания героя за этот бой.
func poisonTargets(m build.Model, limit float64) float64 {
	return min(limit, math.Floor(max(0, configured(m, "nearbyEnemies", 0))))
}

func plagueDamage(m build.Model, r *calculation.Result, groups []*damageGroup) {
	s := r.Stats
	if s["PlagueTransfers"] <= 0 {
		return
	}
	dps, seconds := strongestHeroPoison(groups)
	if m.Config["plaguePoisonDPS"].Value != "" {
		dps = configured(m, "plaguePoisonDPS", 0)
		seconds = 0
	} else if dps > 0 {
		assumption(r, "plague.poison", "Для переноса взят один сильнейший яд от попадания героя с сопротивлением основной цели. Остаток длительности по умолчанию равен полному сроку этого яда.")
	}
	seconds = configured(m, "plaguePoisonRemaining", seconds)
	if dps <= 0 || seconds <= 0 {
		missing(r, "plaguePoisonDPS", "Для урона от перенесённого яда задайте его урон в секунду и оставшуюся длительность.")
		return
	}
	s["PlagueSpreadPoisonDPS"] = dps
	s["PlagueSpreadSeconds"] = seconds
	s["PlagueSpreadDamage"] = dps * seconds * s["PlagueTransfers"]
}

func heraldUtilitySupport(r *calculation.Result, local *modifier.List, p clientmeta.Part, action, source string) bool {
	if addUtilityStats(r, local, p, action, source) {
		return true
	}
	if action == decayHerald || action == "HeraldOfBloodPlayer" {
		return heraldHitSupport(local, p, action, source)
	}
	return bloodAreaSupport(local, p, source)
}

func heraldHitSupport(local *modifier.List, p clientmeta.Part, action, source string) bool {
	if len(p.Stats) != 1 || len(p.Flags)+len(p.Values)+len(p.Base) != 0 {
		return false
	}
	if v := p.Stats["support_close_combat_attack_damage_+%_final_from_distance"]; v > 0 {
		local.Add("CloseCombat", modifier.Base, v, source)
		return true
	}
	if v := p.Stats["non_skill_base_all_damage_%_to_gain_as_chaos"]; action == decayHerald && v > 0 {
		local.Add("HeraldExtraChaos", modifier.Base, v, source)
		return true
	}
	return bloodAreaSupport(local, p, source)
}

func decayEffect(m build.Model, r *calculation.Result, g build.Gem, chain clientmeta.Chain, local modifier.List, source string) {
	a := chain.Root
	grant, hit := a.Parts[0], a.Parts[1]
	mods := append(utilityModifiers(r), local...)
	s := r.Stats
	perHit := grant.Value(g.Level, "skill_grants_apply_X_decay_on_hit_with_non_herald_attacks")
	s["ChayulaDecayPerHit"] = local.Resolve("HeraldBuff", nil).Apply(perHit, modifier.Floor)
	s["ChayulaIndicator"] = grant.Value(g.Level, "skill_show_decay_indicator_when_enemies_have_X_decay")
	const radius = "active_skill_base_area_of_effect_radius"
	s["ChayulaExplosionRadius"] = (hit.Value(g.Level, radius) + a.QualityBonus(g.Quality, radius)) * areaScale(mods, 0, 0)
	s["ChayulaChaosPerDecay"] = hit.Value(g.Level, "skill_deal_X_chaos_damage_per_decay_consumed")
	s["ChayulaDamagePerDecay"] = heraldHitDamage(m, r, mods, "Chayula", "chaos", s["ChayulaChaosPerDecay"])
	active := chain.Linked[0]
	speed := mods.Resolve("Speed", modifier.Scope{"attack": true}).Apply(1, modifier.Exact)
	s["DreamersWrathSeconds"] = active.Timing(g.Level).Base / max(.01, speed)
	s["DreamersWrathDepth"] = active.Parts[0].Value(g.Level, "herald_of_chayula_active_maximum_proliferation_depth")
	assumption(r, source, "Разложение накапливается от попаданий атак героя, кроме Вестников. Порог значка не вызывает взрыв сам по себе. Укажите смертельное попадание или порог применения «Гнева Спящего». Для взрыва показан урон до защиты соседей, без цепочки между удалёнными группами.")
}

func strongestHeroPoison(groups []*damageGroup) (float64, float64) {
	dps, seconds := 0., 0.
	for _, g := range groups {
		if g.strikes <= 0 || !heroHitSource(g) {
			continue
		}
		dose := g.damage.PoisonHit()
		if dose.Chance > 0 && dose.DPS > dps {
			dps, seconds = dose.DPS, dose.Seconds
		}
	}
	return dps, seconds
}
