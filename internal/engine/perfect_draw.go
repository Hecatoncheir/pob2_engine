package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const drawDash = "PerfectDrawPlayer"
const drawSlash = "PerfectDrawSlashPlayer"

// Игрок задаёт результат выпуска. Ширина окна сама по себе не задаёт его начало.
func perfectDraw(m build.Model, r *calculation.Result, g build.Gem, source string, effect string) bool {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	prepareTimedWindow(m, r, g, a, source)
	s := r.Stats
	base := a.Timing(g.Level).Base
	held := configured(m, "supportChannelSeconds", base)
	if held <= 0 {
		held = base
	}
	s["ChannelHeldSeconds"] = min(p.Value(g.Level, "base_maximum_channel_time_ms")/1000, max(held, s["ChannelMinSeconds"]))
	s["ChannelEndSeconds"] = base * p.Value(g.Level, "channel_end_duration_as_%_of_use_time") / 100
	s["PerfectDrawSeconds"] = s["ChannelHeldSeconds"] + s["ChannelEndSeconds"]
	s["FixedAttackSeconds"] = base
	s["PerfectDrawNoCooldown"] = s["PerfectRelease"]
	s["RaisedShield"] = 1
	s["PerfectDrawAttackSpeedPct"] = r.Modifiers.Resolve("Speed", modifier.Scope{"attack": true, "melee": true}).Increased
	assumption(r, source+".timing", "Удержание задано условиями, по умолчанию взято базовое время атаки. Цель находится на пути рывка. При идеальном выпуске она также доступна для рассечения. Вариант рассечения показывает только вторую часть.")
	if effect == drawDash {
		return true
	}
	if s["PerfectRelease"] <= 0 {
		missing(r, "perfectTiming", "Рассечение требует идеального выпуска.")
		return false
	}
	s["PerfectDrawSlashOnly"] = 1
	r.Modifiers.Add("CritBonus", modifier.Increase, s["PerfectDrawAttackSpeedPct"], source+".slash")
	return true
}

func (g *damageGroup) prepareDrawSlash(a clientmeta.Action, level int) {
	s := g.damage.Stats
	if s["PerfectDrawSlashOnly"] > 0 || len(a.Parts) < 2 {
		return
	}
	var extra modifier.List
	extra.Add("CritBonus", modifier.Increase, s["PerfectDrawAttackSpeedPct"], "draw.slash")
	g.timing.normal = g.childPart(a.Parts[1], level, extra)
}
