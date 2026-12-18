package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func prepareRemnants(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	if !r.Modifiers.Resolve("LifeRemnantsGranted", nil).Known {
		warn(r, source, "«Сгустки жизни» требуют узел восхождения «Кровопускание».")
		return
	}
	v := a.Parts[0].Stats
	gain := clientmeta.UtilityValue(a.ID, g.Level)
	if gain <= 0 || v["life_remnants_spawn_remnant_on_hit_vs_enemy_every_X_ms"] <= 0 {
		warn(r, source, "Нет данных о сгустках жизни на этом уровне.")
		return
	}
	s := r.Stats
	s["LifeRemnantGain"] = remnantGain(local, r.Modifiers, gain)
	s["LifeRemnantDelaySeconds"] = local.Resolve("RemnantDelayMS", nil).Base / 1000
	s["LifeRemnantExtraChance"] = min(100, local.Resolve("RemnantExtraChance", nil).Base)
	s["LifeRemnantPickupRangePct"] = local.Resolve("RemnantPickupRange", nil).Increased
	s["LifeRemnantInterval"] = v["life_remnants_spawn_remnant_on_hit_vs_enemy_every_X_ms"] / 1000
	const key = "life_remnants_chance_to_spawn_orb_on_killing_enemy_%"
	s["LifeRemnantKillChance"] = min(100, v[key]+a.Quality[key]*float64(g.Quality)/1000)
	s["LifeRemnantDuration"] = v["base_remnant_duration_ms"] / 1000
	if configured(m, "remnantDistancePct", 0) > 100+s["LifeRemnantPickupRangePct"] {
		diagnostic(r, "info", source, "Сгустки жизни за пределами дальности подбора.")
		return
	}
	if m.Config["collectLifeRemnants"].Value == "true" && m.Config["skipRemnants"].Value != "true" {
		s["CollectLifeRemnants"] = 1
		assumption(r, source, "Сгустки подбираются сразу. Для попаданий используется одна цель, для убийств — заданная частота.")
	} else {
		diagnostic(r, "info", source, "Подбор сгустков выключен. Включите его в условиях боя для восстановления здоровья.")
	}
}

type lifeRemnants struct {
	hits, kills, extra                       remainder
	delay, chance, bonus                     float64
	pending                                  []float64
	next, interval, probability, gain, limit float64
	fromHit, fromKill, restored, peak        float64
	collect                                  bool
}

func remnantsFrom(s map[string]float64) lifeRemnants {
	// В подсказке Overflow клиента 27353744 указан предел в полтора максимума.
	return lifeRemnants{delay: s["LifeRemnantDelaySeconds"], chance: s["LifeRemnantExtraChance"] / 100, interval: s["LifeRemnantInterval"], probability: s["LifeRemnantKillChance"] / 100,
		gain: s["LifeRemnantGain"], limit: math.Floor(1.5 * s["LifeUnreserved"]), collect: s["CollectLifeRemnants"] > 0}
}

func (f *fight) remnantHit(s map[string]float64) {
	if f.remnants.gain <= 0 || s["AverageDamage"] <= 0 {
		return
	}
	chance, ok := s["HitChance"]
	if !ok {
		chance = 100
	}
	f.remnants.hit(f, chance/100)
}

func (v *lifeRemnants) hit(f *fight, chance float64) {
	if v.gain <= 0 || v.hits.take(chance) < 1 || f.now+1e-9 < v.next {
		return
	}
	v.next = f.now + v.interval
	v.fromHit++
	v.pickup(f)
}

func (v *lifeRemnants) kill(f *fight) {
	if v.gain > 0 && v.kills.take(v.probability) > 0 {
		v.fromKill++
		v.pickup(f)
	}
}

func (v *lifeRemnants) pickup(f *fight) {
	extra := v.extra.take(v.chance)
	v.bonus += extra
	if !v.collect {
		return
	}
	for range int(1 + extra) {
		if v.delay > 0 {
			v.pending = append(v.pending, f.now+v.delay)
		} else {
			v.restore(f)
		}
	}
}

func (v *lifeRemnants) restore(f *fight) {
	if !f.takeRemnant("Life", v.gain) {
		return
	}
	// Бюджет исключает последнюю единицу жизни, которую нельзя потратить.
	n := min(v.gain, max(0, v.limit-1-f.life.current))
	f.life.current += n
	f.life.recovered += n
	v.restored += n
	v.peak = max(v.peak, f.life.current-f.life.cap)
}

func (v *lifeRemnants) report(s map[string]float64, remaining float64) {
	if v.gain <= 0 {
		return
	}
	s["LifeRemnantsFromHits"] = v.fromHit
	s["LifeRemnantsFromKills"] = v.fromKill
	s["LifeRemnantsRestored"] = v.restored
	s["LifeRemnantBonusCount"] = v.bonus
	s["LifeRemnantsPending"] = float64(len(v.pending))
	s["LifeOverflowPeak"] = v.peak
	if v.collect {
		s["RotationLifeRemaining"] = min(v.limit, remaining)
	}
}
