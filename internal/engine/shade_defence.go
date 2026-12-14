package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"math"
	"slices"
)

const decoyID = "Metadata/Items/Gems/SkillGemAscendancyScapegoat"

func (b *bladeSeries) scapegoat(m build.Model, d native.SkillDamage) {
	if d.Mods.Resolve("Scapegoat", nil).Base <= 0 {
		return
	}
	chains := clientmeta.Actions(decoyID)
	if len(chains) != 1 || len(chains[0].Linked) != 1 {
		return
	}
	for _, group := range m.Groups {
		if len(group.Gems) == 0 || group.Gems[0].ID != decoyID || !group.Enabled || !group.Gems[0].Enabled {
			continue
		}
		cooldown := chains[0].Linked[0].Cooldown[group.Gems[0].Level]
		rate := d.Mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact)
		if rate <= 0 || cooldown[1] <= 0 {
			return
		}
		b.triggerCooldown = float64(cooldown[1]) / 1000 / rate
		b.capacity = cooldown[0] + int(d.Stats["ExtraCooldownUses"])
		b.stock = b.capacity
		b.interval = configured(m, "incomingInterval", 0)
		b.nextIncoming = b.interval
		d.Stats["ScapegoatCooldown"] = b.triggerCooldown
		d.Stats["ScapegoatUses"] = float64(b.capacity)
		return
	}
}

func (b *bladeSeries) incoming(now float64) {
	if b.interval < .1 || b.triggerCooldown <= 0 {
		return
	}
	for b.nextIncoming <= now+1e-9 {
		at := b.nextIncoming
		b.nextIncoming += b.interval
		for b.stock < b.capacity && b.ready <= at+1e-9 {
			b.stock++
			b.ready += b.triggerCooldown
		}
		if b.stock <= 0 {
			continue
		}
		if b.stock == b.capacity {
			b.ready = at + b.triggerCooldown
		}
		b.stock--
		b.triggered++
		b.spawn(at)
	}
}

// Входящий урон задан верхней границей равномерного диапазона.
// Среднее минимума из двух независимых бросков находится в трети диапазона.
func incomingRoll(minPct, unluckyPct float64) float64 {
	low := min(100, max(0, minPct)) / 100
	return low + (1-low)*(.5-min(100, max(0, unluckyPct))/600)
}

type recoupWindow struct {
	end, rate float64
	pool      string
}

func (p *defenceSeries) restoreRecoup(s map[string]float64, at float64) {
	for _, v := range p.recoup {
		p.restoreWindow(s, v, max(0, min(at, v.end)-p.at))
	}
	p.recoup = slices.DeleteFunc(p.recoup, func(v recoupWindow) bool { return v.end <= at })
}

func (p *defenceSeries) shareWithShade(s map[string]float64, hit float64) float64 {
	if p.at >= p.shadeUntil {
		return hit
	}
	transfer := min(p.shadeLife, hit*s["ShadeInterceptPct"]/100)
	if transfer <= 0 {
		return hit
	}
	p.shadeLife -= transfer
	p.intercepted += transfer
	if pct := s["ShadeRecoupPct"]; pct > 0 {
		duration := s["RecoupSeconds"]
		if duration <= 0 {
			duration = 8
		}
		p.recoup = append(p.recoup, recoupWindow{p.at + duration, transfer * pct / (duration * 100), "ShadeLife"})
	}
	return hit - transfer
}

func (p *defenceSeries) setShade(s map[string]float64) {
	p.shadeLife = s["ShadeLife"]
	p.shadeUntil = math.Inf(1)
	if duration, ok := s["ShadeDuration"]; ok {
		p.shadeUntil = p.at + duration
	}
}

func (p *defenceSeries) createDecoy(s map[string]float64) {
	cooldown := s["ScapegoatCooldown"]
	if cooldown <= 0 || p.life <= 0 {
		return
	}
	for p.stock < int(s["ScapegoatUses"]) && p.triggerReady <= p.at+1e-9 {
		p.stock++
		p.triggerReady += cooldown
	}
	if p.stock == 0 {
		return
	}
	if p.stock == int(s["ScapegoatUses"]) {
		p.triggerReady = p.at + cooldown
	}
	p.stock--
	if _, ok := s["ScapegoatShadeDuration"]; ok {
		p.shadeLife = s["ScapegoatShadeLife"]
		p.shadeUntil = p.at + s["ScapegoatShadeDuration"]
		return
	}
	p.setShade(s)
}

func (p *defenceSeries) loseLife(hit float64) {
	// Рунический барьер принимает только остаток смертельного удара.
	if hit < p.life || p.ward <= 0 {
		p.life = max(0, p.life-hit)
		return
	}
	cost := hit - p.life + 1
	absorbed := min(p.ward, cost)
	p.wardSpent += absorbed
	p.ward -= absorbed
	p.life = 1
	if absorbed+1e-9 < cost {
		p.life = 0
	}
}
