package engine

import (
	"context"
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type shieldState struct {
	recent, active, full bool
}

type combatSchedule struct {
	interval, shield, delay float64
	order                   string
	recent                  bool
	snapshots               map[shieldState]map[string]float64
}

func (p *stormPlan) schedule(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result) error {
	p.delay = configured(m, "pickupDelay", 0)
	p.order = m.Config["stormOrder"].Value
	p.interval = configured(m, "incomingInterval", 0)
	p.recent = m.Config["hitRecently"].Value == "true"
	p.shield = min(r.Stats["EnergyShield"], configured(m, "initialShield", r.Stats["EnergyShield"]))
	if m.Config["hasEnergyShield"].Value == "false" {
		p.shield = 0
	}
	if combatMode(m) != "combat" {
		return nil
	}
	if p.interval > 0 && r.Stats["ReferencePhysicalHit"] > 0 {
		missing(r, "physicalHit", "Для входящих попаданий укажите урон хотя бы одного типа. Контрольный удар из расчёта EHP не используется в ротации.")
		p.interval = 0
	}
	p.snapshots = map[shieldState]map[string]float64{}
	m.Config = maps.Clone(m.Config)
	for _, key := range []shieldState{{}, {active: true}, {recent: true}, {recent: true, active: true}, {active: true, full: true}, {recent: true, active: true, full: true}} {
		setFlag(&m, "hitRecently", key.recent)
		setFlag(&m, "hasEnergyShield", key.active)
		setFlag(&m, "fullEnergyShield", key.full)
		aux, err := c.evaluateSkill(ctx, m, calculation.Result{Stats: map[string]float64{}})
		if err != nil {
			return err
		}
		for _, e := range []string{"lightning", "cold"} {
			scope := native.HitScope("spell", e)
			aux.Stats[e] = aux.Modifiers.Resolve("Damage", scope).Increased - r.Modifiers.Resolve("Damage", scope).Increased
		}
		p.snapshots[key] = aux.Stats
	}
	assumption(r, "rotation.incoming", "Указанный интервал относится к прошедшим ударам после проверок уклонения и блока. Для них моделируются потери ресурсов, перезарядка щита и изменение уклонения и скорости передвижения.")
	return nil
}

func (b *stormRun) beginDefence() {
	b.shieldNow = b.shield
	b.f.logShield = &b.shieldNow
	if b.snapshots != nil {
		b.f.mystic.shared = &b.shieldNow
	}
	b.lastHit = math.Inf(-1)
	if b.recent {
		b.rechargeAt = b.stats["EnergyShieldRechargeDelay"]
		b.lastHit = 0
	}
	if b.interval > 0 {
		b.after(b.interval, b.receive)
	}
}

func (b *stormRun) protection() map[string]float64 {
	return b.snapshots[shieldState{b.f.now < b.lastHit+4, b.shieldNow > 0, b.shieldNow > 0 && b.shieldNow >= b.stats["EnergyShield"]}]
}

func (b *stormRun) receive() {
	s := b.protection()
	b.lastHit = b.f.now
	b.out["IncomingHits"]++
	hit := s["EstimatedHitTaken"]
	if hit > 0 {
		b.absorb(hit, s)
		if damage := s["PhasedDamage"]; damage > 0 && s["PhasedDelay"] > 0 {
			b.after(s["PhasedDelay"], func() {
				b.out["PhasedDamagePaid"] += damage
				b.spendPools(damage, s, 1)
			})
		}
	}
	b.after(b.interval, b.receive)
}

func (b *stormRun) absorb(hit float64, s map[string]float64) {
	factor := 1 + (clientmeta.Defence().ChaosShieldCost-1)*s["EstimatedChaosHitTaken"]/hit
	b.spendPools(hit, s, factor)
}

func (b *stormRun) spendPools(hit float64, s map[string]float64, factor float64) {
	b.rechargeAt = b.f.now + s["EnergyShieldRechargeDelay"]
	shield := min(b.shieldNow, hit*(1-s["ShieldBypassPct"]/100)*factor)
	b.shieldNow -= shield
	b.f.lostFullShield(b.shieldNow + shield)
	hit -= shield / factor
	mana := min(b.f.mana.current, hit*s["ManaBeforeLifePct"]/100)
	b.f.air.crossing(b.f.mana.current, b.f.mana.current-mana, b.f.now)
	b.f.mana.current -= mana
	b.out["IncomingManaLost"] += mana
	life := max(0, hit-mana)
	b.out["IncomingLifeLost"] += min(b.f.life.current+1, life)
	b.dead = life >= b.f.life.current+1
	b.f.life.current = max(0, b.f.life.current-life)
}

// Точные границы интервалов не зависят от того, когда произойдёт следующее заклинание.
func (b *stormRun) tickDefence(end float64) {
	if b.snapshots == nil {
		return
	}
	start := b.f.now
	activeAt := start
	if b.shieldNow == 0 {
		activeAt = max(start, b.rechargeAt)
	}
	rate := b.stats["EnergyShieldRechargePerSecond"]
	if rate == 0 && b.shieldNow == 0 {
		activeAt = end
	}
	fullAt := end
	if b.shieldNow > 0 && b.shieldNow >= b.stats["EnergyShield"] {
		fullAt = start
	} else if rate > 0 {
		fullAt = min(end, max(start, b.rechargeAt)+(b.stats["EnergyShield"]-b.shieldNow)/rate)
	}
	b.out["FullShieldUptimePct"] += (end - fullAt) * 100 / b.f.seconds
	b.shieldNow = min(b.stats["EnergyShield"], b.shieldNow+rate*max(0, end-max(start, b.rechargeAt)))
	recentEnd := min(end, max(start, b.lastHit+4))
	activeAt = min(end, activeAt)
	b.out["HitRecentlyUptimePct"] += (recentEnd - start) * 100 / b.f.seconds
	b.out["ShieldUptimePct"] += (end - activeAt) * 100 / b.f.seconds
	b.integrateDefence(start, recentEnd, activeAt, fullAt, true)
	b.integrateDefence(recentEnd, end, activeAt, fullAt, false)
}

func (b *stormRun) integrateDefence(start, end, activeAt, fullAt float64, recent bool) {
	off := b.snapshots[shieldState{recent, false, false}]
	on := b.snapshots[shieldState{recent, true, false}]
	full := b.snapshots[shieldState{recent, true, true}]
	complete := end - min(end, max(fullAt, start))
	active := end - min(end, max(activeAt, start))
	for _, k := range []string{"Evasion", "MovementSpeedPct", "EvadeChance"} {
		b.out["RotationAverage"+k] += (off[k]*(end-start-active) + on[k]*(active-complete) + full[k]*complete) / b.f.seconds
	}
}

func (b *stormRun) trackDamage(damage float64) {
	pool := b.stats["EnemyHitPool"]
	if pool == 0 || b.out["TargetKillPct"] > 0 {
		return
	}
	b.targetDamage += damage
	if b.targetDamage >= pool {
		b.out["TargetKillPct"] = 100
		b.out["TargetKillSeconds"] = b.f.now
	}
}

func (b *stormRun) tickEffects(end float64) {
	b.tickDefence(end)
	for _, v := range []struct {
		name  string
		until float64
	}{
		{"Electrocution", b.electrocutedUntil}, {"Drenched", b.wetUntil}, {"RecentCrit", b.critUntil},
		{"RecentShock", b.shockUntil}, {"RecentRemnant", b.remnantUntil}, {"RecentInfusion", b.infusedUntil},
		{"StaticShocks", b.staticUntil},
	} {
		duration := max(0, min(end, v.until)-b.f.now)
		b.out[v.name+"UptimePct"] += 100 * duration / b.f.seconds
	}
}
