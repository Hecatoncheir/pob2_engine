package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func wardBuff(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	value := func(k string) float64 { return a.Parts[0].Value(g.Level, k) + a.QualityBonus(g.Quality, k) }
	s := r.Stats
	switch a.ID {
	case "SorceryWardPlayer":
		pct := value("aegis_unique_shield_max_value_from_%_armour_evasion")
		s["SorceryWardMaximum"] = math.Floor(min(value("aegis_unique_shield_max_value_unscalable_cap"), (s["Armour"]+s["Evasion"])*pct/100))
		s["SorceryWardDelay"] = value("aegis_recharge_delay_ms") / 1000
	case "SirensScalesPlayer":
		s["ScalesManaDrain"] = value("skill_mana_degeneration_per_minute") / 60
		r.Modifiers.Add("PhysicalFlatTaken", modifier.Base, value("skill_physical_damage_taken_+"), source)
		r.Modifiers.Add("ColdFlatTaken", modifier.Base, value("skill_cold_damage_taken_+"), source)
		assumption(r, source, "Чешуя активна на протяжении боя. Для длительного применения нужен приток маны не ниже расхода.")
	case "PowerLeylinesPlayer":
		s["PowerLeylineHold"] = value("skill_leylines_lifetime_ms") / 1000
		s["PowerLeylineRespawn"] = value("skill_leylines_respawn_time_ms") / 1000
		s["PowerLeylineContact"] = configured(m, "leylineContactSeconds", 0)
	default:
		s["LeylineWardLoss"] = value("skill_leylines_ward_degeneration_per_minute") / 60
		s["LeylineDamagePct"] = value("skill_leylines_damage_+%_final")
		s["LeylineRespawn"] = value("skill_leylines_respawn_time_ms") / 1000
		s["LeylineContact"] = configured(m, "leylineContactSeconds", 0)
	}
}

func (p *defenceSeries) absorbSpellWard(hit float64, s map[string]float64) float64 {
	if p.sorceryReady > 0 && p.at+timeEpsilon >= p.sorceryReady {
		p.sorcery = s["SorceryWardMaximum"]
		p.sorceryReady = 0
		s["SorceryWardRecharges"]++
	}
	if p.sorcery <= 0 {
		return hit
	}
	eligible := s["EstimatedFireHitTaken"] + s["EstimatedColdHitTaken"] + s["EstimatedLightningHitTaken"]
	if _, ok := s["WardExtraAbsorption"]; ok {
		eligible = s["EstimatedHitTaken"]
	}
	used := min(p.sorcery, hit*eligible/max(.0001, s["EstimatedHitTaken"]))
	if used <= 0 {
		return hit
	}
	p.sorcery -= used
	s["SorceryWardAbsorbed"] += used
	if s["SorceryWardDelay"] > 0 {
		p.sorceryReady = p.at + s["SorceryWardDelay"]
	}
	return hit - used
}

type leylineState struct {
	end, loss, bonus, respawn, ready  float64
	hold, period, powerEnd, nextPower float64
}

func (f *fight) setupLeylines(s map[string]float64) {
	l := &f.gems.lines
	l.end, l.loss, l.bonus, l.respawn = s["LeylineContact"], s["LeylineWardLoss"], s["LeylineDamagePct"], s["LeylineRespawn"]
	l.powerEnd, l.hold = s["PowerLeylineContact"], s["PowerLeylineHold"]
	l.period = l.hold + s["PowerLeylineRespawn"]
	if l.hold > 0 && l.hold <= l.powerEnd {
		l.nextPower = l.hold
	}
}

func (l *leylineState) boundary(f *fight, end float64) float64 {
	if l.nextPower > 0 {
		end = min(end, l.nextPower)
	}
	if l.loss <= 0 || f.now >= l.end {
		return end
	}
	if l.ready > f.now+timeEpsilon {
		return min(end, l.ready)
	}
	net := l.loss - f.chainState.regen
	ward := *f.chainState.pool(f)
	if net > 0 && ward > timeEpsilon {
		return min(end, l.end, f.now+ward/net)
	}
	return min(end, l.end)
}

func (f *fight) leylineTick(from, to float64) {
	l := &f.gems.lines
	if l.nextPower > 0 && to+timeEpsilon >= l.nextPower {
		f.charges.pools[power].add(to, 1)
		f.gems.add("PowerLeylinesConsumed", 1)
		l.nextPower += l.period
		if l.nextPower > l.powerEnd+timeEpsilon {
			l.nextPower = 0
		}
	}
	if l.loss <= 0 || from >= l.end || from+timeEpsilon < l.ready {
		return
	}
	pool := f.chainState.pool(f)
	span := max(0, min(l.end, to)-from)
	if *pool <= timeEpsilon {
		l.ready = from + l.respawn
		return
	}
	spent := min(*pool+span*f.chainState.regen, l.loss*span)
	*pool = max(0, refillWard(*pool, f.chainState.capacity, span*f.chainState.regen-spent))
	f.chainState.last = to
	if f.defence != nil {
		f.defence.series.wardAdvanced = to
	}
	f.gems.add("LeylineWardSpent", spent)
	f.gems.add("LeylineActiveSeconds", spent/l.loss)
	if *pool <= timeEpsilon {
		l.ready = to + l.respawn
	}
}

func (f *fight) leylineFactor(g *damageGroup) float64 {
	l := f.gems.lines
	if l.bonus <= 0 || g.minion || f.now >= l.end || f.now < l.ready || *f.chainState.pool(f) <= 0 {
		return 1
	}
	return 1 + l.bonus/100
}
