package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const wyvernDevourAction = "WyvernDevourPlayer"

func prepareWyvernDevour(m build.Model, r *calculation.Result, g build.Gem, source string) bool {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	maxCorpses := 1 + p.Value(g.Level, "wyvern_devour_max_extra_corpses_to_consume")
	corpses := min(maxCorpses, math.Floor(configured(m, "nearbyCorpses", 0)))
	life := p.Value(g.Level, "wyvern_devour_life_restoration")
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["DevourCorpseLimit"], s["DevourCorpsesPerUse"] = maxCorpses, corpses
	s["DevourLifePerCorpse"], s["DevourLifePerUse"] = life, life*corpses
	s["DevourPowerChargesPerUse"] = corpses
	s["DevourDashRangeMetres"] = p.Value(g.Level, "base_melee_dash_range") / 10
	s["DevourFlaskCharmChargeChance"] = a.QualityBonus(g.Quality, "wyvern_devour_flask_charm_charge_gain_chance_%")
	warn(r, source, "Для заданного рывка к трупу оценён один удар по цели в области приземления. Восстановление и заряды показаны за одно поглощение до ограничений. Выбор добиваемого врага, время рывка и расход трупов в ротации пока не рассчитаны.")
	if corpses == 0 {
		missing(r, "nearbyCorpses", "Для расчёта поглощения укажите число доступных трупов.")
		return false
	}
	return configured(m, "actionTravel", 0) > 0
}
