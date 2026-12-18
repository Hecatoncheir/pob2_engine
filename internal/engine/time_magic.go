package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	riftAction   = "TemporalRiftPlayer"
	mirageAction = "DancingMiragesPlayer"
	freezeAction = "TimeFreezePlayer"
	snapAction   = "TimeSnapPlayer"
	jadeAction   = "EncaseInJadePlayer"
)

type timeMagic struct {
	jadeSkill         *damageGroup
	groups            []*damageGroup
	interval, next    float64
	oldest            int
	past              []riftSnapshot
	wind              float64
	jade, rate, after float64
}
type riftSnapshot struct{ at, life, mana, shield float64 }

func (f *fight) startTimeMagic(m build.Model, r *calculation.Result, groups []*damageGroup) {
	v := &f.gems.timeMagic
	for _, g := range groups {
		if g.rite == nil {
			continue
		}
		f.setupTimeRite(m, r, g, groups)
		f.setupGift(m, r, g, groups)
	}
	if len(v.past) > 0 {
		f.snapshotRift()
	}
}

func (f *fight) setupTimeRite(m build.Model, r *calculation.Result, g *damageGroup, groups []*damageGroup) {
	v := &f.gems.timeMagic
	switch g.rite.id {
	case riftAction, mirageAction:
		v.interval = g.rite.value("temporal_rift_snapshot_interval") / 1000
		v.past = make([]riftSnapshot, int(g.rite.value("temporal_rift_maximum_snapshots")))
		g.ready = configured(m, "rewindAfterSeconds", v.interval*float64(len(v.past)))
		assumption(r, "gem.rift", "Снимки сохраняют ресурсы. Положение на карте не меняет заданное расстояние до противника. Скорость от миража действует до первого полученного удара, защитные показатели фиксированы на начало боя.")
	case snapAction:
		v.groups = groups
		g.ready = configured(m, "snapAfterSeconds", 1)
	case freezeAction:
		assumption(r, "gem.time", "По одной цели остановка времени применяется после окончания её сопротивления. Удары остальных противников продолжаются.")
	case jadeAction:
		v.jadeSkill = g
		v.jade = configured(m, "initialJade", 0)
		v.rate = configured(m, "jadePerSecond", 0)
		g.ready = v.jadeReadyAt(f.seconds)
	case exchangeAction:
		if r.Stats["MaxRunicWard"] <= 0 {
			missing(r, "gem.animus", "Для Обмена анимой нужен рунический оберег.")
		}
	}
}

func (v *timeMagic) boundary(end float64) float64 {
	if v.interval > 0 && len(v.past) > 0 {
		return min(end, v.next)
	}
	return end
}

func (f *fight) snapshotRift() {
	v := &f.gems.timeMagic
	if v.interval <= 0 || len(v.past) == 0 || v.next > f.now+timeEpsilon {
		return
	}
	v.past[v.oldest] = riftSnapshot{f.now, f.life.current, f.mana.current, *f.shieldPool()}
	v.oldest = (v.oldest + 1) % len(v.past)
	v.next += v.interval
}

func (f *fight) castTimeMagic(g *damageGroup) bool {
	switch g.rite.id {
	case riftAction, mirageAction:
		f.rewind(g)
	case snapAction:
		f.resetCooldowns(g)
	case freezeAction:
		f.timeStop(g)
	case jadeAction:
		f.useJade(g)
	default:
		return false
	}
	return true
}

func (f *fight) rewind(g *damageGroup) {
	v := &f.gems.timeMagic
	if len(v.past) == 0 {
		return
	}
	old := v.past[v.oldest]
	if v.next <= v.interval*float64(len(v.past)) {
		old = v.past[0]
	}
	f.gems.add("RewindUses", 1)
	f.gems.stats["RewindAge"] = f.now - old.at
	if g.rite.id == mirageAction {
		v.wind = min(10, g.rite.value("gain_x_tailwind_stacks_on_skill_use"))
		f.gems.stats["MirageTailwind"] = v.wind
		return
	}
	f.gems.add("RiftLifeDelta", old.life-f.life.current)
	f.gems.add("RiftManaDelta", old.mana-f.mana.current)
	f.gems.add("RiftShieldDelta", old.shield-*f.shieldPool())
	f.life.current, f.mana.current = old.life, old.mana
	*f.shieldPool() = old.shield
	if d := f.defence; d != nil {
		for _, p := range d.series.phased {
			f.gems.add("RiftDelayedPrevented", p.amount)
		}
		d.series.phased = nil
	}
}

func (f *fight) tailwindTime(g *damageGroup, cast float64) float64 {
	wind := f.gems.timeMagic.wind
	trinity := f.gems.elements.speed(f.gems.stats)
	if wind <= 0 && trinity == 0 {
		return cast
	}
	extra := max(0, wind-f.gems.stats["TailwindStacks"]) * 2
	inc := g.damage.Mods.Resolve("Speed", modifier.Scope{"spell": g.damage.Stats["AttackDamagePct"] == 0, "attack": g.damage.Stats["AttackDamagePct"] > 0}).Increased
	base := max(1, 100+inc)
	return cast * base / (base + extra + trinity)
}

func (f *fight) resetCooldowns(self *damageGroup) {
	for _, g := range f.gems.timeMagic.groups {
		if g == self || g.damage.Stats["Cooldown"] <= 0 {
			continue
		}
		if g.resetStock(f.now) {
			f.gems.add("TimeSnapResets", 1)
		}
	}
}

func (g *damageGroup) cooldownStock() *useStock {
	stock := g.reserve
	if g.link != nil {
		stock = &g.link.useStock
	}
	if g.grenade != nil {
		stock = g.grenade
	}
	return stock
}

func (g *damageGroup) resetStock(now float64) bool {
	stock := g.cooldownStock()
	if stock != nil {
		full := int(max(1, g.damage.Stats["StoredUses"]))
		if stock.stock >= full {
			return false
		}
		stock.stock, stock.next = full, 0
	} else if g.ready <= now {
		return false
	}
	g.ready = now
	return true
}

func (f *fight) timeStop(g *damageGroup) {
	v := &f.chainState
	if f.now >= v.freezeReady {
		v.frozenUntil = f.now + g.rite.value("base_skill_effect_duration")/1000
		v.freezeReady = f.now + g.rite.value("time_freeze_resistance_duration_ms")/1000
		f.gems.add("TimeStoppedSeconds", min(f.seconds, v.frozenUntil)-f.now)
	}
	g.ready = max(g.ready, v.freezeReady)
}

func (v *timeMagic) jadeReadyAt(end float64) float64 {
	if v.jade >= 1 {
		return v.after
	}
	if v.rate <= 0 {
		return end
	}
	return v.after + (1-v.jade)/v.rate
}

func (f *fight) jadeDepleted() {
	v := &f.gems.timeMagic
	if v.jadeSkill == nil || f.now >= v.after || f.defence.series.jade > 0 {
		return
	}
	v.after = f.now
	v.jadeSkill.ready = v.jadeReadyAt(f.seconds)
}

func (f *fight) jadeReady() bool {
	v := &f.gems.timeMagic
	return f.now+timeEpsilon >= v.jadeReadyAt(f.seconds)
}

func (f *fight) useJade(g *damageGroup) {
	v := &f.gems.timeMagic
	stacks := min(10, math.Floor(v.jade+(f.now-v.after)*v.rate+timeEpsilon))
	v.jade = 0
	v.after = f.now + g.rite.value("base_skill_effect_duration")/1000
	amount := f.gems.stats["Life"] * stacks * (g.rite.value("maximum_life_%_damage_absorbed_per_jade_consumed") + g.damage.Stats["JadeGuardQuality"]) / 100
	if d := f.defence; d != nil {
		d.series.jade, d.series.jadeEnd = amount, v.after
	}
	g.ready = v.jadeReadyAt(f.seconds)
	f.gems.add("JadeConsumed", stacks)
	f.gems.add("JadeGuardGranted", amount)
}
