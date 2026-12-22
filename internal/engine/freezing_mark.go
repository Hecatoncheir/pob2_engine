package engine

import (
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// На общей цели учитываем не более двух срабатываний одной метки.
type freezingMark struct {
	appliedAt                                      int
	expires, duration, buildup, extra, armourBreak float64
	life, mana, groundMS                           float64
	eternal                                        bool
	starts                                         []float64
	triggered                                      int
}

func markTrigger(mods *modifier.List, c clientmeta.Chain, source string) bool {
	p := c.Root.Parts[0]
	if len(p.Flags) != 1 || len(p.Stats) != 0 {
		return false
	}
	if p.Has("marks_avoid_consumption_when_first_activated") {
		mods.Add("EternalMark", modifier.Base, 1, source)
		return true
	}
	if !p.Has("support_trigger_shocked_ground_on_mark_activate") || len(c.Linked) != 1 || len(c.Linked[0].Parts) != 1 {
		return false
	}
	shock := c.Linked[0].Parts[0]
	ms := shock.Stats["base_skill_effect_duration"]
	if ms <= 0 || shock.Stats["chance_to_trigger_shocked_ground_on_mark_activated_%"] != 100 {
		return false
	}
	mods.Add("ChargedMarkMS", modifier.Base, ms, source)
	return true
}

func prepareFreezingMark(r *calculation.Result, g build.Gem, a clientmeta.Action, mods modifier.List, source string) {
	p := a.Parts[0]
	duration := append(utilityModifiers(r), mods...).Resolve("SkillDuration", nil)
	s := r.Stats
	if base := clientmeta.Level(g.ID, g.Level).Mana; base >= 0 {
		costs := append(utilityModifiers(r), mods...)
		mana := costs.Resolve("ManaCost", nil).Apply(float64(base), modifier.Exact)
		s["FreezingMarkManaCost"] = costs.Resolve("SkillCost", nil).Apply(mana, modifier.Floor)
	}
	s["FreezingMarkSeconds"] = duration.Apply(p.Value(g.Level, "base_skill_effect_duration")/1000, modifier.Exact)
	s["FreezingMarkBuffSeconds"] = duration.Apply(p.Value(g.Level, "base_secondary_skill_effect_duration")/1000, modifier.Exact)
	if bonus := mods.Resolve("MarkedArmourBreak", nil); bonus.Known {
		s["MarkedArmourBreakTakenPct"] = bonus.Increased
	}
	for _, key := range []string{"MarkLifeLeech", "MarkManaLeech"} {
		if v := mods.Resolve(key, nil); v.Known {
			s[key+"Pct"] = v.Base / 100
		}
	}
	if mods.Resolve("EternalMark", nil).Known {
		s["EternalMark"] = 1
	}
	if v := mods.Resolve("ChargedMarkMS", nil); v.Known {
		s["ChargedMarkMS"] = duration.Apply(v.Base, modifier.Exact)
		assumption(r, source+".ground", "При срабатывании метки цель остаётся на заряженной земле. Шок от земли усреднён по времени и не складывается с более сильным шоком.")
	}
	s["FreezingMarkColdPct"] = p.Value(g.Level, "freezing_mark_damage_buff_damage_%_to_gain_as_cold")
	const k = "freezing_mark_hit_damage_freeze_multiplier_+%_final"
	s["FreezingMarkBuildupPct"] = p.Value(g.Level, k) + a.QualityBonus(g.Quality, k)
	assumption(r, source, "Цель отмечена перед началом боя. Заморозка до истечения метки даёт дополнительный урон от холода следующим попаданиям. Вечная метка позволяет обновить усиление второй заморозкой. Повторное наложение метки не предполагается.")
}

func newFreezingMark(s map[string]float64, rate float64) freezingMark {
	m := freezingMark{armourBreak: s["MarkedArmourBreakTakenPct"], expires: s["FreezingMarkSeconds"], duration: s["FreezingMarkBuffSeconds"], buildup: s["FreezingMarkBuildupPct"], extra: s["FreezingMarkColdPct"]}
	m.life, m.mana = s["MarkLifeLeechPct"], s["MarkManaLeechPct"]
	m.eternal, m.groundMS = s["EternalMark"] > 0, s["ChargedMarkMS"]
	if rate > 0 {
		m.consume(1 / rate)
		if m.eternal {
			m.consume(2 / rate)
		}
	}
	return m
}

func (m *freezingMark) consume(now float64) {
	if m.active(now) {
		m.starts = append(m.starts, now)
	}
}

func (m freezingMark) active(now float64) bool {
	return now < m.expires && (!m.consumed() || now < m.starts[len(m.starts)-1])
}
func (m freezingMark) consumed() bool {
	count := len(m.starts) - m.appliedAt
	return count > 1 || !m.eternal && count > 0
}

func (f *fight) chargedGround(now float64) {
	m := &f.frost.mark
	for m.triggered < len(m.starts) && m.starts[m.triggered] <= now {
		f.gains.shocked.start(m.starts[m.triggered], f.seconds, m.groundMS, 1)
		m.triggered++
	}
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
	for _, start := range m.starts {
		if now >= start && now < start+m.duration {
			return m.extra
		}
	}
	return 0
}

func (m freezingMark) report(s map[string]float64, end float64) {
	var buff buffWindow
	for i, start := range m.starts {
		if start >= end {
			break
		}
		s["FreezingMarkActivations"] = float64(i + 1)
		buff.start(start, end, 1000*m.duration, 1)
		if i == len(m.starts)-1 && m.consumed() {
			s["FreezingMarkConsumedAt"] = start
		}
	}
	if buff.uptime > 0 {
		s["FreezingMarkBuffUptimePct"] = 100 * buff.uptime / end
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
