package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const (
	hollowFocusAction = "HollowFocusPlayer"
	hollowFocusWave   = "HollowFocusNovaPlayer"
)

func hollowFocusStats(r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	bell, wave := a.Parts[0], a.Parts[1]
	const spawnRadius = "active_skill_base_secondary_area_of_effect_radius"
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["BaseSkillRadius"] = wave.Value(g.Level, "active_skill_base_area_of_effect_radius")
	s["QualitySecondaryRadius"] = a.QualityBonus(g.Quality, spawnRadius)
	s["SpectralBellBaseInterval"] = bell.Value(g.Level, "base_cooldown_modifiable_repeat_interval_ms") / 1000
	s["SpectralBellBaseDuration"] = bell.Value(g.Level, "base_secondary_skill_effect_duration") / 1000
	s["SpectralBellRecallDistance"] = bell.Value(g.Level, "bell_distance_limit_for_recall") / 10
	s["SpectralBellHitLimit"] = bell.Value(g.Level, "bell_hit_limit")
	s["SpectralBellLimit"] = bell.Value(g.Level, "spectral_bells_maximum_active_bells")
	s["SpectralBellWaveCooldown"] = wave.Value(g.Level, "bell_shockwave_cooldown_ms") / 1000
	warn(r, source, "Показан урон одной ударной волны по цели в её области, по оружию в основной руке. Появление и разрушение колоколов, оглушение подготовленных целей и частота волн пока не рассчитаны.")
}
