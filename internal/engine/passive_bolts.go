package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Отдельный запас переживает стрельбу другими типами болтов.
type passiveBolts struct {
	since, until, loaded, fired, activations float64
}

func passiveBoltStats(m build.Model, r *calculation.Result, a clientmeta.Ammunition, g build.Gem, source string) {
	s := r.Stats
	load := a.Load.Stats
	if a.Shot.ID == "CrossbowRequiemPlayer" {
		s["AnguishLimit"] = load["rapidshot_requiem_base_buff_count_requirement"]
		s["AnguishPerSecond"] = load["rapidshot_requiem_number_of_stacks_per_minute"] / 60
		s["RequiemDuration"] = load["rapidshot_requiem_active_duration_ms"] / 1000
		s["InitialAnguish"] = min(s["AnguishLimit"], configured(m, "initialAnguish", 0))
		s["BaseManaCost"] = 0
		s["QualityRadius"] = a.Shot.QualityBonus(g.Quality, "active_skill_base_area_of_effect_radius")
		assumption(r, source+".requiem", "Оружие копит муки до полной зарядки. Во время действия «Реквиема» боеприпасы не расходуются. Следующее накопление начинается по окончании эффекта.")
		return
	}
	p := a.Shot.Parts[0]
	s["HailInterval"] = p.Stats["rain_hit_delay_ms"] / 1000
	s["HailMinBolts"] = configured(m, "hailMinBolts", 1)
	s["InitialHailBolts"] = configured(m, "initialHailBolts", 0)
	r.Modifiers.Add("ChillMagnitude", modifier.More, p.Value(g.Level, "active_skill_chill_effect_+%_final"), source)
	r.Modifiers.Add("FreezeBuildup", modifier.More, p.Value(g.Level, "active_skill_hit_damage_freeze_multiplier_+%_final"), source)
	assumption(r, source+".hail", "Град накапливается в фоне и выпускает все заряды за одну оплату. Число попаданий по выбранной цели ограничено запасом и условием попаданий за применение.")
}

func (p *rotationPlan) passiveMagazine(g *damageGroup) {
	s := g.damage.Stats
	switch {
	case s["HailInterval"] > 0 && s["BoltReloadSeconds"] > 0:
		interval := s["BoltReloadSeconds"]
		g.ready = max(0, (min(s["HailMinBolts"], s["BoltCount"])-s["InitialHailBolts"])*interval)
		g.shot.passive.since = -min(s["InitialHailBolts"], s["BoltCount"]) * interval
		g.shot.projectiles = int(max(1, math.Floor(g.damage.Target.HitsPerUse)))
		g.damage.Target = singleTarget(g.damage.Target)
	case s["AnguishPerSecond"] > 0:
		g.ready = (s["AnguishLimit"] - s["InitialAnguish"]) / s["AnguishPerSecond"]
	default:
		return
	}
	p.fight.independent = true
}

func (g *damageGroup) spendPassive(now, cast float64) {
	if g.shot == nil {
		return
	}
	v, s := &g.shot.passive, g.damage.Stats
	if s["AnguishPerSecond"] > 0 {
		if now+timeEpsilon >= v.until {
			v.until = now + s["RequiemDuration"]
			v.activations++
		}
		if now+2*cast > v.until+timeEpsilon {
			g.ready = v.until + s["AnguishLimit"]/s["AnguishPerSecond"]
		}
		return
	}
	if s["HailInterval"] == 0 || s["BoltReloadSeconds"] <= 0 {
		return
	}
	interval := s["BoltReloadSeconds"]
	count := math.Floor((now - v.since + timeEpsilon) / interval)
	v.loaded = min(count, s["BoltCount"])
	v.since += count * interval
	g.ready = v.since + min(s["HailMinBolts"], s["BoltCount"])*interval
}

func (f *fight) hail(g *damageGroup, factor float64) {
	b := g.shot
	v := &b.passive
	v.fired += v.loaded
	for i := range min(b.projectiles, int(v.loaded)) {
		at := f.now + b.delay + float64(i)*g.damage.Stats["HailInterval"]
		f.queueAttack(scheduledAttack{hit: g, at: at, factor: factor})
	}
}
