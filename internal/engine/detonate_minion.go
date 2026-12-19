package engine

import (
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const (
	detonateMinionID     = "Metadata/Items/Gem/SkillGemDetonateMinion"
	detonateMinionAction = "DestructiveLinkSkeletonBombadierMinion"
	arsonistSummon       = "SummonSkeletalArsonistsPlayer"
	detonationLifeLimit  = "command_minion_target_ally_below_x_life"
	detonationLifeFire   = "arsonist_destructive_link_%_of_life_as_fire_damage"
)

func detonationStats(r *calculation.Result, level, quality int) (clientmeta.Action, float64, float64) {
	a := clientmeta.Actions(detonateMinionID)[0].Root
	p := a.Parts[0]
	limit := p.Value(level, detonationLifeLimit)
	fire := p.Value(level, detonationLifeFire) + a.QualityBonus(quality, detonationLifeFire)
	s := r.Stats
	s["ArsonistExplosionLifeLimit"] = limit
	s["ArsonistExplosionLifeAsFirePct"] = fire
	return a, limit, fire
}

func describeDetonateMinion(r *calculation.Result, g build.Gem, source string) {
	a, _, _ := detonationStats(r, g.Level, g.Quality)
	r.Stats["ArsonistExplosionAttackDamagePct"] = a.Parts[0].Damage[g.Level] / 100
	warn(r, source, "Взрыв исполняет скелет-поджигатель по команде. Для расчёта выберите его призыв и укажите здоровье цели команды.")
}

func (c *creature) arsonistTargetLife(m build.Model) float64 {
	return c.life * configured(m, "allyLifePercent", 100) / 100
}

func (c *creature) prepareArsonistExplosion(m build.Model, r *calculation.Result, a *actionSeries) {
	explosion, limit, fire := detonationStats(r, a.level, a.quality)
	c.searchRadius = a.child("command_minion_target_ally_search_radius") / 10
	area := a.owner.damage.Mods.Resolve("MinionArea", nil).Apply(1, modifier.Exact)
	radius := explosion.Parts[0].Value(a.level, "active_skill_base_area_of_effect_radius") / 10 * math.Sqrt(max(0, area))
	c.explosionMiss = configured(m, "arsonistExplosionDistance", 0) > radius
	r.Stats["ArsonistSearchRadiusMetres"] = c.searchRadius
	r.Stats["ArsonistExplosionRadiusMetres"] = radius
	commandLimit := a.child(detonationLifeLimit)
	c.detonationLimit = min(commandLimit, limit)
	c.profile.Command.Stats = maps.Clone(c.profile.Command.Stats)
	c.profile.Command.Stats[detonationLifeFire] = fire
	r.Stats["ArsonistCommandLifeLimit"] = commandLimit
	r.Stats["ArsonistTargetCurrentLife"] = c.arsonistTargetLife(m)
	r.Stats["ArsonistTargetMaximumLife"] = c.life
}
