package engine

import (
	"context"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func grenadeEffects(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) bool {
	switch a.ID {
	case "ExplosiveGrenadePlayer", "MeleeGrenadeLauncherPlayer":
		return true
	case "ToxicGrenadePlayer":
		if !validPoisonCloud(a, g.Level) {
			return false
		}
		s := r.Stats
		s["GasGrenadeLevel"] = float64(g.Level)
		s["GemEffectSeconds"] = a.Parts[1].Stats["base_skill_effect_duration"] / 1000
		s["GasGrenadeCloudPct"] = a.Parts[1].Damage[g.Level] / 100
		s["GasExplosionAttackPct"] = a.Parts[2].Damage[g.Level] / 100
		assumption(r, source+".gas", "Газ появляется после взрыва гранаты. Цель остаётся в области, где действует самый сильный некротический яд. Детонатор подрывает только уже образовавшиеся облака.")
		return true
	case "ClusterGrenadePlayer":
		return clusterStats(m, r, g, a, source)
	case "OilGrenadePlayer":
		return oilStats(m, r, g, a, source)
	case "FlashGrenadePlayer":
		return flashStats(m, r, a.Parts[0], source)
	case "SulphiteGrenadePlayer":
		return sulphiteStats(m, r, g, a.Parts[0], source)
	case "ShockGrenadePlayer":
		return electricGrenade(r, g, a.Parts[0], source)
	}
	return false
}

func electricGrenade(r *calculation.Result, g build.Gem, p clientmeta.Part, source string) bool {
	ms := p.Stats["base_secondary_skill_effect_duration"]
	if ms <= 0 || !electricBuildup(r, g, p, source) {
		return false
	}
	r.Stats["VoltaicDurationMS"] = ms
	return true
}

func electricBuildup(r *calculation.Result, g build.Gem, p clientmeta.Part, source string) bool {
	if !p.Has("base_lightning_damage_can_electrocute") {
		return false
	}
	pct := p.Value(g.Level, "active_skill_electrocutes_as_though_dealt_damage_+%_final")
	r.Modifiers.Add("CanElectrocute", modifier.Base, 1, source)
	r.Modifiers.Add("ElectrocuteBuildup", modifier.More, pct, source)
	if !r.Modifiers.Resolve("CannotElectrocute", nil).Known {
		r.Stats["ElectrocuteMultiplier"] = r.Modifiers.Resolve("ElectrocuteBuildup", nil).Apply(1, modifier.Exact)
	}
	return true
}

func (f *fight) voltaicHit(g *damageGroup) {
	ms := g.damage.Stats["VoltaicDurationMS"]
	if ms <= 0 || g.voltaicHits.take(g.damage.ExpectedHits()) < 1 {
		return
	}
	ms = g.damage.Mods.Resolve("SkillDuration", nil).Apply(ms, modifier.Exact)
	f.hazards.voltaic.start(f.now, f.seconds, ms, 1)
}

func clusterStats(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) bool {
	if len(a.Parts) != 2 || !a.Parts[1].Has("is_cluster_grenade_bomblet") || a.Parts[1].Damage[g.Level] <= 0 {
		return false
	}
	main, mini := a.Parts[0], a.Parts[1]
	s := r.Stats
	s["ClusterHeatCost"] = main.Stats["consume_X_heat_on_skill_use"]
	s["ClusterHeatFirePct"] = main.Stats["active_skill_all_damage_%_as_fire_if_heat_is_consumed"]
	if m.Config["consumedHeat"].Value == "true" {
		r.Modifiers.Add("GainFire", modifier.Base, main.Stats["active_skill_all_damage_%_as_fire_if_heat_is_consumed"], source)
		s["ClusterHeatConsumed"] = s["ClusterHeatCost"]
	}
	if g.StatSet > 1 {
		return true
	}
	s["ClusterLevel"] = float64(g.Level)
	s["ClusterMiniCount"] = mini.Stats["base_number_of_projectiles"]
	s["MiniFuseSeconds"] = mini.Stats["base_skill_detonation_time"] / 1000
	s["ClusterMiniHits"] = min(s["ClusterMiniCount"], configured(m, "clusterGrenadeHits", 0))
	assumption(r, source+".cluster", "Малые гранаты разлетаются кольцом. По умолчанию учитывается только центральный взрыв. Число попаданий малыми гранатами можно задать отдельно. Жар расходуется в момент броска. Явное условие расхода жара действует при каждом броске.")
	return true
}

// Для малой гранаты нужен тот же расчёт границ урона и округления,
// что и при явном выборе второй части умения в редакторе.
func (c *Calculator) prepareCluster(ctx context.Context, m build.Model, g *damageGroup) error {
	if g.damage.Stats["ClusterMiniHits"] <= 0 {
		return nil
	}
	return c.prepareSecondaryHit(ctx, m, g, &g.cluster, "ClusterGrenadeMiniPlayer", g.damage.Stats["ClusterLevel"])
}

func (c *Calculator) prepareSecondaryHit(ctx context.Context, m build.Model, g *damageGroup, out **childAttack, id string, level float64) error {
	m.Groups = slices.Clone(m.Groups)
	group := &m.Groups[g.index-1]
	group.Gems = slices.Clone(group.Gems)
	group.Gems[0].StatSet = 2
	skill, err := c.secondary(ctx, m, g.index)
	if err != nil {
		return err
	}
	skill.Stats["SupportLevel"] = level
	skill.Stats["Cooldown"] = 0
	d := native.SkillDamage{Target: singleTarget(g.damage.Target), Stats: skill.Stats, Mods: skill.Modifiers}
	*out = &childAttack{hit: &damageGroup{id: id, index: g.index, damage: d, automatic: true, grantedAttack: true, life: g.life, mana: g.mana}}
	g.children = append(g.children, *out)
	return nil
}

func (g *damageGroup) fireCluster(f *fight, factor float64) {
	for range int(g.damage.Stats["ClusterMiniHits"]) {
		g.cluster.casts++
		f.extraStrike(g.cluster.hit, factor)
	}
}
