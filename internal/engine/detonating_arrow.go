package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func detonatingArrowStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	s := r.Stats
	const key = "detonating_arrow_max_number_of_stages"
	limit := math.Floor(p.Value(g.Level, key) + a.QualityBonus(g.Quality, key))
	if limit <= 0 || len(a.Parts) != 2 || !a.Has("Detonator") || !a.Has("Bow") || !a.Has("Channel") {
		warn(r, source, "Не удалось определить максимум стадий «Взрывной стрелы».")
		return
	}
	channelStats(m, r, g, a)
	s["DetonatingStageLimit"] = limit
	s["DetonatingGainPerStage"] = p.Value(g.Level, "detonating_arrow_all_damage_%_to_gain_as_fire_per_stage")
	s["DetonatingEndFraction"] = p.Stats["channel_skill_end_animation_duration_multiplier_permyriad"] / 10000
	s["DetonatingStartFraction"] = p.Stats["channel_start_lock_cancelling_of_attack_time_%"] / 100
	s["BaseSecondaryRadius"] = a.Parts[1].Stats["active_skill_base_secondary_area_of_effect_radius"]
	assumption(r, source+".stages", "Стадии распределены равномерно за время атаки. По умолчанию стрела выпускается при полной зарядке. Учитывается одно попадание по цели в конце полёта. Только полностью заряженная стрела взрывает газ.")
}

// Удержание оплачивается до выпуска. Завершающая анимация задерживает
// следующее действие, но не даёт стадий и не расходует ману.
func detonatingStages(r *calculation.Result, kind, element string) {
	s := r.Stats
	limit := s["DetonatingStageLimit"]
	if limit == 0 {
		return
	}
	scope := native.HitScope(kind, element)
	speed := r.Modifiers.Resolve("Speed", scope).Apply(1, modifier.Exact)
	seconds := r.Modifiers.Resolve("Seconds", scope).Apply(0, modifier.Exact)
	if speed <= 0 || seconds <= 0 {
		return
	}
	full := seconds / speed
	held := s["ChannelHeldSeconds"]
	if held <= 0 {
		held = full
	}
	held = max(held, full*s["DetonatingStartFraction"])
	n := min(limit, math.Floor(held/full*limit+timeEpsilon))
	s["ChannelHeldSeconds"] = held
	s["ChannelEndSeconds"] = full * s["DetonatingEndFraction"]
	s["DetonatingStages"] = n
	s["DetonatingGainFire"] = n * s["DetonatingGainPerStage"]
	r.Modifiers.Add("GainFire", modifier.Base, s["DetonatingGainFire"], "gem.detonatingArrow")
	if n == limit {
		r.Modifiers.Add("AreaHit", modifier.Base, 1, "gem.detonatingArrow")
	}
}
