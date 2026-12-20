package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const lunarCold = "wolf_lunar_blessing_all_damage_%_to_gain_as_cold_damage"

type lunarBlessing struct {
	source  *actionSeries
	windows []lunarWindow
}
type lunarWindow struct{ start, end, bonus float64 }

func (b *lunarBlessing) at(t float64) float64 {
	for i := len(b.windows) - 1; i >= 0; i-- {
		v := b.windows[i]
		if t >= v.start && t < v.end {
			return v.bonus
		}
	}
	return 0
}

func (a *actionSeries) bless(f *fight) {
	rage := math.Floor(f.rage.current)
	f.rage.spend(rage)
	extra := rage * a.root("skill_lunar_blessing_extend_buff_by_X_ms_per_rage")
	a.expires = f.now + effectSeconds(a.owner.damage.Mods, a.root(effectTime)+extra)
	a.owner.ready = max(a.owner.ready, a.expires)
	w := lunarWindow{f.now, a.expires, a.root(lunarCold)}
	f.gems.moon.source = a
	f.gems.moon.windows = append(f.gems.moon.windows, w)
	f.gems.add("LunarRageSpent", rage)
	f.gems.add("LunarSeconds", min(f.seconds, a.expires)-f.now)
	f.gems.stats["LunarBlessingColdPct"] = w.bonus
}

// Перезарядка одна на серию, а задержка своя у каждого луча.
// Порождённые удары сами следующую серию не вызывают.
func (f *fight) moonbeams(g *damageGroup) {
	a := f.gems.moon.source
	if a == nil || f.now >= a.expires || !g.isWolfMelee() {
		return
	}
	if !a.available(f.now) || a.credit.take(min(1, g.damage.ExpectedHits())) < 1 {
		return
	}
	a.stock.take(f.now, a.cooldown)
	n := 1 + a.child("wolf_lunar_blessing_beam_attack_extra_beams_to_trigger")
	f.gems.add("LunarBeams", n)
	start := f.now + a.child("wolf_lunar_blessing_beam_attack_delay_ms")/1000
	gap := a.child("wolf_lunar_blessing_beam_attack_delay_between_beams_ms") / 1000
	for i := range int(min(n, a.overlap)) {
		a.attack(f, 0, start+float64(i)*gap, 1)
	}
}

// У дочернего попадания идентификатор части, а не самого камня.
// Признак ближнего боя берём у действия, чтобы исключить осколки и лучи.
func (g *damageGroup) isWolfMelee() bool {
	return g.wolfMelee || clientmeta.HasTag(g.id, "Wolf") && clientmeta.HasTag(g.id, "Melee")
}
