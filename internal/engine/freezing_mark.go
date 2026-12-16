package engine

import (
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// На общей цели метка расходуется один раз, независимо от числа групп.
type freezingMark struct {
	expires, duration, buildup, extra, armourBreak float64
	activated                                      bool
	start                                          float64
}

func prepareFreezingMark(r *calculation.Result, g build.Gem, a clientmeta.Action, mods modifier.List, source string) {
	p := a.Parts[0]
	duration := append(utilityModifiers(r), mods...).Resolve("SkillDuration", nil)
	s := r.Stats
	s["FreezingMarkSeconds"] = duration.Apply(p.Value(g.Level, "base_skill_effect_duration")/1000, modifier.Exact)
	s["FreezingMarkBuffSeconds"] = duration.Apply(p.Value(g.Level, "base_secondary_skill_effect_duration")/1000, modifier.Exact)
	if bonus := mods.Resolve("MarkedArmourBreak", nil); bonus.Known {
		s["MarkedArmourBreakTakenPct"] = bonus.Increased
	}
	s["FreezingMarkColdPct"] = p.Value(g.Level, "freezing_mark_damage_buff_damage_%_to_gain_as_cold")
	const k = "freezing_mark_hit_damage_freeze_multiplier_+%_final"
	s["FreezingMarkBuildupPct"] = p.Value(g.Level, k) + a.QualityBonus(g.Quality, k)
	assumption(r, source, "Цель отмечена перед началом боя. Первая заморозка до истечения метки дарует герою дополнительный урон от холода для следующих попаданий. Повторное наложение метки не предполагается.")
}

func newFreezingMark(s map[string]float64, rate float64) freezingMark {
	m := freezingMark{armourBreak: s["MarkedArmourBreakTakenPct"], expires: s["FreezingMarkSeconds"], duration: s["FreezingMarkBuffSeconds"], buildup: s["FreezingMarkBuildupPct"], extra: s["FreezingMarkColdPct"]}
	if rate > 0 {
		m.consume(1 / rate)
	}
	return m
}

func (m *freezingMark) consume(now float64) {
	if !m.activated && now < m.expires {
		m.activated = true
		m.start = now
	}
}

func (m freezingMark) active(now float64) bool {
	return now < m.expires && (!m.activated || now < m.start)
}

func (m freezingMark) multiplier(now float64) float64 {
	if m.active(now) {
		return 1 + m.buildup/100
	}
	return 1
}

func (m freezingMark) breakFactor(now float64) float64 {
	if m.active(now) {
		return 1 + m.armourBreak/100
	}
	return 1
}

func (m freezingMark) cold(now float64) float64 {
	if !m.activated || now < m.start || now >= m.start+m.duration {
		return 0
	}
	return m.extra
}

func (m freezingMark) report(s map[string]float64, end float64) {
	if m.activated && m.start < end {
		s["FreezingMarkConsumedAt"] = m.start
		s["FreezingMarkBuffUptimePct"] = 100 * min(end-m.start, m.duration) / end
	}
}

func (g *damageGroup) applyMark(pct, factor float64) {
	if pct == 0 || g.damage.Mods.Resolve("AvatarOfFire", nil).Known {
		return
	}
	delta := g.damage.Stats["AverageDamage"] * pct / 100
	g.markWeight += delta * factor
	g.damage = withMark(g.damage, delta)
}

func withMark(d native.SkillDamage, delta float64) native.SkillDamage {
	if delta == 0 {
		return d
	}
	d.Stats = maps.Clone(d.Stats)
	d.Stats["ColdAverage"] += delta
	d.Stats["AverageDamage"] += delta
	return d
}
