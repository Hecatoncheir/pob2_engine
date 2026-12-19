package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const starbornOnslaught = "StarbornOnslaughtPlayer"

func starbornStats(r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	p := a.Parts[0]
	read := func(key string) float64 { return p.Value(g.Level, key) }
	const count = "empyrean_descent_number_of_explosions"
	s := r.Stats
	s["StarbornExplosionLimit"] = math.Floor(read(count) + a.QualityBonus(g.Quality, count))
	s["StarbornFirstExplosionDelay"] = read("empyrean_descent_secondary_explosions_initial_delay_ms") / 1000
	s["StarbornExplosionInterval"] = read("empyrean_descent_secondary_explosions_delay_ms") / 1000
	s["StarbornFissures"] = read("base_number_of_fissures")
	s["StarbornFissureLimit"] = read("volcanic_fissure_base_maximum_number_of_fissures")
	s["StarbornFissureSeconds"] = read("base_skill_effect_duration") / 1000
	s["StarbornExplosionInnerRadius"] = read("empyrean_descent_secondary_explosions_inner_radius") / 10
	s["StarbornExplosionOuterRadius"] = read("empyrean_descent_secondary_explosions_outer_radius") / 10
	s["StarbornExplosionRadius"] = a.Parts[1].Value(g.Level, "active_skill_base_area_of_effect_radius") / 10
	warn(r, source, "Учтены прямой удар при полной славе и заданное число первых попаданий звездопада. Положение взрывов, расселины и получение славы от охлаждения требуют отдельной проверки.")
}

func (f *fight) starbornStrike(g *damageGroup, a *attackSeries, factor float64) {
	f.strikeOnce(g, factor)
	s := g.damage.Stats
	first, interval := s["StarbornFirstExplosionDelay"], s["StarbornExplosionInterval"]
	for i := range a.sequence.hits {
		at := f.now + first + float64(i)*interval
		if at > f.seconds+timeEpsilon {
			return
		}
		a.follow.pending++
		f.queueAttack(scheduledAttack{hit: a.follow.normal, owner: g, at: at, factor: factor})
	}
}
