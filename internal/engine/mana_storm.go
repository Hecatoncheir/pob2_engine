package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

type manaStorm struct {
	end, bonusEnd, gain, drain, share float64
}

func stormStats(s map[string]float64, a clientmeta.Action, g build.Gem) {
	value := func(key string) float64 { return a.Parts[0].Value(g.Level, key) + a.QualityBonus(g.Quality, key) }
	s["StormDrainPct"] = a.Timing(g.Level).Cost["ManaPercentPerMinute"] / 60
	s["StormCostPct"] = value("mana_tempest_mana_cost_%_to_add_to_cost_per_second")
	s["StormGainPct"] = value("non_skill_base_all_damage_%_to_gain_as_lightning_with_spells_from_buff")
	s["StormSplitTargets"] = value("mana_tempest_empowered_spells_split_to_X_additional_targets")
	s["StormLinger"] = value("mana_tempest_effects_linger_X_ms") / 1000
}

func (m *manaStorm) open(s map[string]float64, now, stay float64) {
	m.end = now + stay
	m.bonusEnd = m.end + s["StormLinger"]
	m.gain = s["StormGainPct"]
	m.drain = s["Mana"] * s["StormDrainPct"] / 100
	m.share = s["StormCostPct"] / 100
}

func (f *fight) openStorm() {
	s := f.gems.stats
	if s["TempestFlask"] > 0 && f.mana.current > 0 {
		f.gems.magic.storm.open(s, 0, f.seconds)
	}
}

func (m *manaStorm) close(now float64) {
	m.end = now
	m.bonusEnd = now
}

func (f *fight) stormBoundary(limit float64) float64 {
	m := &f.gems.magic.storm
	if m.end <= f.now {
		return limit
	}
	limit = min(limit, m.end)
	p := &f.mana
	e := p.strongest(f.now)
	if e.rate > 0 {
		limit = min(limit, e.end)
	}
	if rate := m.drain + p.loss - p.regen - e.rate; rate > 0 && p.current > 0 {
		limit = min(limit, f.now+p.current/rate)
	}
	return limit
}

func (f *fight) stormRefill(now float64) {
	p := &f.mana
	m := &f.gems.magic.storm
	if f.now >= m.end {
		p.refill(f.now, now)
		return
	}
	end := min(now, m.end)
	old := p.loss
	p.loss += m.drain
	p.refill(f.now, end)
	p.loss = old
	f.gems.add("TempestDrain", m.drain*(end-f.now))
	f.gems.add("TempestSeconds", end-f.now)
	if p.current <= timeEpsilon {
		m.close(end)
	}
	if end < now {
		p.refill(end, now)
	}
}
