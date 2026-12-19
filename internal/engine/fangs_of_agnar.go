package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const (
	agnarImpact    = "FangsOfAgnarPlayer"
	agnarSwordBase = "Metadata/Items/Weapons/TwoHandWeapons/TwoHandSwords/FourTwoHandSword3"
)

func fangsOfAgnarStats(r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	impact, crystal, slash := a.Parts[0], a.Parts[1], a.Parts[2]
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["AgnarWallLife"] = impact.Value(g.Level, "frost_wall_maximum_life")
	s["AgnarWallDuration"] = impact.Value(g.Level, "base_skill_effect_duration") / 1000
	s["AgnarWallExpansionInterval"] = impact.Value(g.Level, "wall_expand_delay_ms") / 1000
	s["AgnarWallLengthMetres"] = impact.Value(g.Level, "wall_maximum_length") / 10
	s["AgnarCrystalAttackPct"] = crystal.Damage[g.Level] / 100
	s["AgnarCrystalRadius"] = crystal.Value(g.Level, "active_skill_base_secondary_area_of_effect_radius") / 10
	s["AgnarSlashAttackPct"] = slash.Damage[g.Level] / 100
	s["AgnarSlashRadius"] = slash.Value(g.Level, "active_skill_base_area_of_effect_radius") / 10
	warn(r, source, "Оценён прямой удар при завершении. Показаны параметры взмахов и кристаллов. Длительность анимации, разрастание стен и попадания кристаллов пока не рассчитаны.")
}
