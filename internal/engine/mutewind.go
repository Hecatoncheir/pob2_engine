package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func describeMutewind(r *calculation.Result, g build.Gem) {
	if g.ID != "Metadata/Items/Gems/SkillGemTempestOfTheMutewind" {
		return
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return
	}
	a := chains[0].Root
	p := a.Parts[0]
	durability := p.Value(g.Level, "tempest_of_the_mutewind_base_durability")
	cost := p.Value(g.Level, "tempest_of_the_mutewind_durability_consumed_by_slams")
	r.Stats["MutewindDurability"] = durability
	r.Stats["MutewindSlamHitCost"] = cost
	if cost > 0 {
		r.Stats["MutewindMaxSlamsNoOtherHits"] = math.Floor(durability / cost)
	}
	r.Stats["MutewindSlamDelaySeconds"] = p.Value(g.Level, "mutewind_slam_trigger_delay_ms") / 1000
	r.Stats["MutewindQualityColdPct"] = a.QualityBonus(g.Quality, "tempest_of_the_mutewind_projectile_added_cold_damage_%_of_weapon_damage")
}
