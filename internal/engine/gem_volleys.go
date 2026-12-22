package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

type volleyState struct {
	coverage, last     float64
	initial, fragments int
}

func (a *attackSeries) setupVolley(m build.Model, r *calculation.Result) {
	switch a.id {
	case "RainOfArrowsPlayer":
		a.volley.coverage = configured(m, "rainHitPercent", 100) / 100
		assumption(r, "attack.rain", "Доля стрел, попадающих в цель, задана в условиях боя. По умолчанию это верхняя оценка 100 %. Новый дождь заменяет предыдущий.")
	case "FreezingSalvoPlayer":
		a.volley.initial = int(configured(m, "initialSalvoSeals", a.part.Value(a.level, "base_maximum_seals_for_skill")))
		a.volley.fragments = int(configured(m, "salvoIceFragments", 0))
		assumption(r, "attack.salvo", "До первого залпа по умолчанию накоплен полный запас печатей. Повторы направлены в основную цель, подрывы фрагментов учитываются отдельно.")
	}
}

func (a *attackSeries) arrows(extra int, charged bool) int {
	n := a.part.Value(a.level, "base_number_of_projectiles") + float64(extra)
	if charged {
		n *= a.part.Value(a.level, "rain_of_arrows_projectile_count_multiplier_per_frenzy_charge") / 100
	}
	return int(n)
}

func (f *fight) launchRain(g *damageGroup, a *attackSeries, factor float64) {
	charged := f.charges.pools[frenzy].current >= 1 && f.charges.consume(g, frenzy, 1) > 0
	n := a.arrows(int(g.bonus("AdditionalProjectiles")), charged)
	first := a.part.Value(a.level, "rain_hit_delay_ms")
	// Качество ускоряет падение стрел, число стрел и задержка до первого попадания независимы.
	step := a.part.Value(a.level, "rain_of_arrows_delay_per_arrow") / (1 + g.damage.Stats["RainArrowSpeedPct"]/100)
	f.attacks = slices.DeleteFunc(f.attacks, func(e scheduledAttack) bool { return e.rain && e.hit == g })
	f.gems.add("RainArrowsLaunched", float64(n))
	for i := range n {
		at := f.now + (first+float64(i)*step)/1000
		if at > f.seconds+timeEpsilon {
			break
		}
		f.queueAttack(scheduledAttack{rain: true, hit: g, at: at, factor: factor * a.volley.coverage})
	}
}

func (a *attackSeries) salvo(now float64, extra int) (int, int) {
	interval := a.part.Value(a.level, "base_skill_seal_gain_interval_ms") / 1000
	cap := int(a.part.Value(a.level, "base_maximum_seals_for_skill"))
	seals := a.volley.initial
	if interval > 0 {
		seals += int(math.Floor((now - a.volley.last + timeEpsilon) / interval))
	}
	a.volley.last = now
	a.volley.initial = 0
	repeats := extra + min(seals, cap)*int(a.part.Value(a.level, "skill_rapid_fire_repeats_per_broken_seal"))
	fragments := min(a.volley.fragments, repeats)
	a.volley.fragments -= fragments
	return repeats, fragments
}

func (f *fight) fireSalvo(g *damageGroup, a *attackSeries, factor float64) {
	repeats, fragments := a.salvo(f.now, int(g.bonus("AdditionalProjectiles")))
	f.gems.add("SalvoRepeats", float64(repeats))
	f.gems.add("SalvoFragments", float64(fragments))
	f.strikeOnce(g, factor)
	for range repeats {
		f.extraStrike(g, factor)
	}
}

type barrageBuff struct {
	source                        *damageGroup
	until, multiplier, delay, cap float64
	repeats                       int
}

func (f *fight) empowerBarrage(g *damageGroup) {
	v := g.rite.value
	charges := f.charges.pools[frenzy].current
	if charges > 0 {
		charges = f.charges.consume(g, frenzy, charges)
	}
	f.gems.barrage = barrageBuff{source: g, until: f.now + v("base_osm_duration")/1000,
		repeats:    int(v("empower_barrage_base_number_of_barrage_repeats") + charges*v("empower_barrage_number_of_barrage_repeats_per_frenzy_charge")),
		multiplier: 1 - (v("empower_barrage_damage_-%_final_with_repeated_projectiles")+g.damage.Stats["QualityRepeatPenalty"])/100,
		delay:      v("empower_barrage_cooldown_%_of_attack_time") / 100, cap: v("empowered_barrage_maximum_cooldown_ms") / 1000}
}

func (f *fight) repeatBarrage(g *damageGroup, factor float64) {
	b := f.gems.barrage
	if b.source == nil || f.now+timeEpsilon >= b.until || !clientmeta.HasTag(g.id, "Barrageable") {
		return
	}
	f.gems.barrage = barrageBuff{}
	b.source.ready = max(b.source.ready, f.now+min(b.cap, g.attackTime()*b.delay))
	f.gems.add("BarrageRepeats", float64(b.repeats))
	for range b.repeats {
		f.extraStrike(g, factor*b.multiplier)
	}
}
