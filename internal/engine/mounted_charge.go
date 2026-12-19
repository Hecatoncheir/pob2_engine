package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Снимок перед первым применением. Расход и накопление ведёт счётчик славы.
func describeMountedGlory(m build.Model, r *calculation.Result, g build.Gem) {
	if g.ID != "Metadata/Items/Gem/SkillGemMountedCharge" {
		return
	}
	actions := clientmeta.Actions(g.ID)
	if len(actions) != 1 || len(actions[0].Root.Parts) == 0 {
		return
	}
	need := actions[0].Root.Parts[0].Value(g.Level, "active_skill_requires_X_glory")
	need = math.Ceil(r.Modifiers.Resolve("ConditionalDifficulty", nil).Apply(need, modifier.Exact))
	current := min(need, max(0, configured(m, "initialGlory", 0)))
	r.Stats["MountedGloryRequired"] = need
	r.Stats["MountedInitialGlory"] = current
	r.Stats["MountedGloryReady"] = 0
	if need > 0 && current >= need {
		r.Stats["MountedGloryReady"] = 1
	}
}

func mountedRide(m build.Model, r *calculation.Result, a clientmeta.Action, g build.Gem, source string) {
	p := a.Parts[0]
	s := r.Stats
	r.Modifiers.Add("SupportGlory", modifier.Base, p.Value(g.Level, "active_skill_requires_X_glory"), source)
	gloryAttackStats(m, r, a, g, source)
	held := max(p.Value(g.Level, "base_minimum_channel_time_ms")/1000, configured(m, "supportChannelSeconds", 0))
	s["MountedRideSeconds"] = held
	s["CastSeconds"] = held + p.Value(g.Level, "channel_skill_start_animation_duration_override_ms")/1000
	s["BaseManaCost"] = held * a.Timing(g.Level).Cost["ManaPerMinute"] / 60
	s["ManaCost"] = math.Floor(s["BaseManaCost"])
	s["MountedBannerSeconds"] = a.Parts[2].Value(g.Level, "base_skill_effect_duration") / 1000
	if m.Config["mountedObstacle"].Value == "true" {
		s["MountedObstacle"] = 1
	}
	mountedBannerStats(m, r, a, g)
	assumption(r, source, "Колесница движется по прямой. Можно задать положение цели и точку разворота. Повторный удар требует выхода из области и нового входа. Без расстояния до цели предполагается одно столкновение при завершении поездки. Препятствие означает взрыв рядом с целью.")
	assumption(r, source+".banner", "Союзник неподвижен на линии движения. После остановки герой остаётся у знамени. Эффекты союзника показаны отдельно от урона героя.")
}

func (f *fight) finishRide(g *damageGroup) {
	if g.damage.Stats["MountedObstacle"] > 0 {
		g.launchPayload(f, "MountedChargeExplosionPlayer", f.now)
	}
	f.gems.add("MountedBannersPlaced", 1)
	f.gems.stats["MountedBannerUntil"] = f.now + g.damage.Stats["MountedBannerSeconds"]
}
