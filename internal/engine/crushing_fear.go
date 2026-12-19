package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const crushingFearAction = "CrushingFearPlayer"

func (c *Calculator) hasCrushingFearGloves(m build.Model) bool {
	item, err := findItem(m, m.Slots["Gloves"])
	return err == nil && c.parseItem(item.Raw).isNamedUnique("Metadata/Items/Armours/Gloves/FourGlovesDex8", "Horror's Flight", "Полёт ужаса")
}

func crushingFearStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	p := clientmeta.Actions(g.ID)[0].Root.Parts[0]
	if p.Has("global_always_hit") {
		r.Modifiers.Add("AlwaysHit", modifier.Base, 1, source)
	}
	if p.Has("kill_enemy_on_hit_if_under_10%_life") {
		r.Modifiers.Add("Cull", modifier.Base, 1, source)
		r.Modifiers.Add("IntrinsicCullStrike", modifier.Base, 1, source)
	}
	prepareCull(m, r)
	r.Stats["DashRangeMetres"] = p.Value(g.Level, "base_melee_dash_range") / 10
	warn(r, source, "Волна оценена отдельно при одном добивании. Убийства обычным уроном, движение при рывке и цепочки волн не рассчитаны.")
}

func (g *damageGroup) prepareCrushingFear(m build.Model) {
	a := g.series
	a.spread = int(max(0, configured(m, "nearbyEnemies", 0)))
	a.follow = &followup{normal: g.areaFollowup(a.other)}
	g.damage.Target.HitsPerUse = 1
}

func (f *fight) crushingFearStrike(g *damageGroup, factor float64) {
	culled := g.support.culled
	f.strikeOnce(g, factor)
	if culled || !g.support.culled {
		return
	}
	a := g.series
	power := f.charges.enemyPower
	area := g.damage.Mods.Resolve("SkillArea", nil).Apply(1, modifier.Exact)
	area *= 1 + power*a.other.Value(a.level, "crushing_fear_area_of_effect_+%_final_per_power_of_culled_enemy")/100
	f.gems.stats["CrushingFearWaveRadius"] = a.other.Value(a.level, "active_skill_base_secondary_area_of_effect_radius") / 10 * math.Sqrt(max(0, area))
	f.gems.add("CrushingFearWaves", 1)
	more := 1 + power*a.other.Value(a.level, "crushing_fear_damage_+%_final_per_power_of_culled_enemy")/100
	d := a.follow.normal.damage.Scaled(factor * more)
	a.secondaryHits += float64(a.spread)
	a.secondaryDamage += d.Calculate(float64(a.spread), nil).Hits
}
