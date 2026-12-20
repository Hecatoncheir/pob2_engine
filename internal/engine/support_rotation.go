package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

// Итоговую цену и скорость читаем после применения бонусов дерева и экипировки.
func finalSupportStats(r *calculation.Result) {
	mods, s := &r.Modifiers, r.Stats
	if mods.Resolve("NoManaCost", nil).Known {
		s["ManaCost"] = 0
	}
	if n := mods.Resolve("PhysicalPerLifeCost", nil).Base; n > 0 {
		pct := min(40, n*math.Floor(s["LifeCost"]/20))
		mods.Add("GainPhysical", modifier.Base, pct, "support.lifeCost")
		s["LifeCostGainPct"] = pct
	}
	if mods.Resolve("ProjectileSpeedToDamage", nil).Known {
		mods.Add("Damage.projectile", modifier.Increase, mods.Resolve("ProjectileSpeed", nil).Increased, "support.ballistics")
	}
	if n := mods.Resolve("CastToProjectileSpeed", nil).Base; n > 0 {
		speed := mods.Resolve("Speed", modifier.Scope{"spell": true}).Increased
		mods.Add("ProjectileSpeed", modifier.Increase, speed*n/100, "support.propulsion")
	}
	if pct := mods.Resolve("ExtraShieldCost", nil).Base; pct > 0 {
		s["SupportShieldCost"] = math.Floor(s["ManaCost"] * pct / 100)
	}
	if ms := mods.Resolve("ChaliceDurationMS", nil).Base; ms > 0 {
		s["ChaliceDuration"] = s["BaseCooldown"] * ms / 1000
	}
	if pct := mods.Resolve("CostAsWard", nil).Base; pct > 0 {
		s["WardCost"] += math.Floor((s["ManaCost"] + s["LifeCost"]) * pct / 100)
	}
	if pct := mods.Resolve("SacrificeLifePct", nil).Base; pct > 0 {
		s["LifeSacrifice"] = math.Floor(s["Life"] * pct / 100)
	}
}

func (g *damageGroup) prepareUses() {
	if g.link != nil || g.grenade != nil {
		return
	}
	s := g.damage.Stats
	if s["Cooldown"] <= 0 {
		return
	}
	if g.bonus("DoubleCooldownUses") > 0 {
		s["StoredUses"] = 2 * max(1, s["StoredUses"]+g.bonus("ExtraCooldownUses"))
	} else if s["BreachReturn"] > 0 {
		s["StoredUses"] += g.bonus("ExtraCooldownUses")
	} else {
		return
	}
	g.reserve = &useStock{stock: int(s["StoredUses"])}
}

func (g *damageGroup) spendReserve(now float64) {
	if g.reserve == nil {
		return
	}
	g.reserve.refill(now, g.damage.Stats)
	g.reserve.take(now, g.damage.Stats)
	g.ready = now
	if g.reserve.stock == 0 {
		g.ready = g.reserve.next
	}
}

func (f *fight) paidSupport(g *damageGroup) {
	f.windWave(g)
	f.useSupport(g)
	f.payGround(g)
	s := g.damage.Stats
	if v := s["LifeSacrifice"]; v > 0 {
		f.life.spend(v)
	}
	if pct := g.bonus("RecoverPerCooldown"); pct > 0 && g.bonus("LockLife") == 0 {
		f.life.restore(s["Life"] * math.Floor(s["Cooldown"]) * pct / 100)
	}
}

func (g *damageGroup) supportFactor() float64 {
	factor := 1 + g.support.more/100
	if g.support.ancestral {
		factor *= 1.3
	}
	if g.zenith {
		factor *= 1 + g.bonus("ZenithDamage")/100
	}
	return factor
}

func (g *damageGroup) periodicBoost(now float64) bool {
	if g.bonus("AlwaysAncestral") > 0 {
		return true
	}
	interval := g.bonus("AncestorInterval")
	if interval <= 0 || g.nextAncestor > now+1e-9 {
		return false
	}
	g.nextAncestor = now + interval/1000
	return true
}
