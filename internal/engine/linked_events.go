package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type killEvents struct {
	bloodLoss                                                       float64
	leech                                                           native.LeechSource
	fullChance                                                      float64
	fullProgress                                                    remainder
	next, interval, life, restored, probability, progress, returned float64
	mana, manaRestored, criticalRate                                float64
	perKill                                                         float64
	critical                                                        remainder
	traps                                                           []*damageGroup
}

func (k *killEvents) prepare(m build.Model, r *calculation.Result, manual []*damageGroup) {
	k.fullChance = min(1, r.Modifiers.Resolve("FullLifeOnKillChance", nil).Base/100)
	k.life = r.Stats["LifeOnKill"] + r.Modifiers.Resolve("LifeGainKill", nil).Base
	k.perKill = r.Stats["ManaRecoveryOnKill"] + math.Floor(r.Stats["Mana"]*r.Modifiers.Resolve("ManaGainKillPct", nil).Base/100)
	chance := r.Modifiers.Resolve("TrapUsePerAilment", nil).Base
	k.probability = min(1, chance*configured(m, "trapAilmentsPerKill", 0)/100)
	if chance > 0 {
		r.Stats["TrapRefundChance"] = 100 * k.probability
	}
	rate := configured(m, "trapKillsPerSecond", 0)
	if rate <= 0 {
		return
	}
	if pct := r.Modifiers.Resolve("BloodLossLeechPct", nil).Base; pct > 0 {
		lost := configured(m, "bloodLossOnKill", 0)
		if r.Stats["EnemyLife"] > 0 {
			lost = min(lost, r.Stats["EnemyLife"])
		}
		k.bloodLoss = lost * pct / 100
		k.leech = native.SkillDamage{Mods: r.Modifiers}.LeechSource("Life", 0, false, false)
		if m.Config["bloodLossOnKill"].Value == "" {
			missing(r, "bloodLossOnKill", "Укажите накопленную потерю крови противника к моменту убийства.")
		}
	}
	k.interval = 1 / rate
	k.mana = r.Stats["ManaOnCriticalKill"]
	k.criticalRate = min(1, configured(m, "criticalKillsPerSecond", 0)/rate)
	k.next = k.interval
	for _, g := range manual {
		if g.link != nil {
			k.traps = append(k.traps, g)
		}
	}
	assumption(r, "rotation.kills", "Убийства дополнительных врагов распределены равномерно. При накоплении единицы ожидаемого шанса возвращается применение каждой ловушки в пределах её запаса.")
}

// Шанс на убийстве не сохраняет применения сверх максимума.
func (k *killEvents) process(f *fight) {
	if k.interval <= 0 || f.now+1e-9 < k.next {
		return
	}
	k.next += k.interval
	k.reward(f)
}

func (k *killEvents) reward(f *fight) {
	f.remnants.kill(f)
	f.createWardDrop(true)
	f.chainKill()
	f.killGlory()
	f.life.addLeech(f.now, k.bloodLoss*k.leech.Amount*(1-f.resistance/100), k.leech)
	amount := k.life
	if k.fullProgress.take(k.fullChance) > 0 {
		amount = f.life.cap
	}
	heal := min(amount, max(0, f.life.cap-f.life.current))
	f.life.current += heal
	k.restored += heal
	mana := min(k.perKill+k.mana*k.critical.take(k.criticalRate), max(0, f.mana.cap-f.mana.current))
	f.mana.current += mana
	k.manaRestored += mana
	k.progress += k.probability
	if k.progress < 1-1e-9 {
		return
	}
	k.progress = max(0, k.progress-1)
	for _, g := range k.traps {
		g.link.refill(f.now, g.damage.Stats)
		if g.link.stock < int(g.damage.Stats["StoredUses"]) {
			g.link.stock++
			k.returned++
		}
	}
}

func isFireDetonator(id string) bool {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 {
		return false
	}
	a := chains[0].Root
	return a.Has("Area") && a.Has("Fire") && !a.Has("Persistent")
}

func (p *rotationPlan) prepareDetonators(r *calculation.Result) {
	h := &p.fight.hazards
	if h.manualDetonate || !r.Modifiers.Resolve("FireDetonator", nil).Known || h.detonated {
		return
	}
	for _, g := range p.manual {
		if g.link == nil && isFireDetonator(g.id) {
			g.detonator = true
			h.waitForFire = true
		}
	}
	if h.waitForFire {
		assumption(r, "rotation.fire", "Поставленные ловушки ждут следующего успешного огненного умения по области. Все находятся в зоне детонатора.")
	}
}

type shockEvents struct {
	primed, overloads                                           float64
	hits                                                        remainder
	jolt                                                        joltState
	threshold, amount, expires, interval, next, count, consumed float64
	uses                                                        int
}

func (v *shockEvents) prepare(m build.Model, r *calculation.Result) {
	v.primed = overloadThresholds[enemyRank(m)]
	v.threshold = configured(m, "electrocutionThreshold", 0)
	if v.threshold <= 0 {
		missing(r, "electrocutionThreshold", "Для электризации задайте порог или включите оценку.")
		return
	}
	if p := r.Stats["EnemyAilmentThresholdMultiplier"]; p > 0 {
		v.threshold *= p
	}
	r.Stats["TargetElectrocutionThreshold"] = v.threshold
	if rate := configured(m, "electrocuteConsumeRate", 0); rate > 0 {
		v.interval = 1 / rate
		v.next = v.interval
	}
}

func (v *shockEvents) tryConsume(now float64) {
	if v.interval <= 0 || now+1e-9 < v.next {
		return
	}
	v.next += v.interval
	if now >= v.expires || v.uses <= 0 {
		return
	}
	v.uses--
	v.consumed++
	if v.uses == 0 {
		v.expires = now
		v.jolt.consume(now)
	}
}

func (v *shockEvents) hit(now float64, d native.SkillDamage, multiplier float64, uses int) {
	if v.threshold <= 0 || now < v.expires || d.Stats["ElementalFocus"] > 0 || d.Mods.Resolve("CannotElectrocute", nil).Known {
		return
	}
	if !v.overload(d) {
		v.amount += d.LightningBuildup() * max(0, multiplier)
		if v.amount < v.threshold {
			return
		}
	}
	v.amount = 0
	v.uses = uses
	v.expires = now + d.Mods.Resolve("ElectrocuteDuration", nil).Apply(clientmeta.Hazards().ElectrocuteSeconds, modifier.Exact)
	pct := d.Mods.Resolve("JoltLightningTaken", nil).Base * d.Mods.Resolve("JoltPerSecond", nil).Base
	v.jolt.start(now, v.expires-now, pct)
	v.count++
}

func (h *hazardState) boundary(next float64) float64 {
	if h.kills.interval > 0 {
		next = min(next, h.kills.next)
	}
	if h.electric.interval > 0 {
		next = min(next, h.electric.next)
	}
	return next
}

func (h *hazardState) report(s map[string]float64) {
	if h.kills.interval > 0 {
		if h.active {
			s["TrapUsesRecovered"] = h.kills.returned
		}
		if h.kills.mana > 0 || h.kills.perKill > 0 {
			s["ManaRecoveredOnKill"] = h.kills.manaRestored
			s["RotationManaRestored"] += h.kills.manaRestored
		}
		s["LifeRecoveredOnKill"] = h.kills.restored
		s["RotationLifeRestored"] += h.kills.restored
	}
	h.reportElectric(s)
	h.impales.report(s)
	if !h.active {
		return
	}
	if h.manualDetonate || h.delay > 0 || h.lifetime > 0 || h.waitForFire || len(h.pending) > 0 || h.expired > 0 {
		s["TrapsExpired"] = float64(h.expired)
		s["TrapsWaiting"] = float64(len(h.pending))
		s["TrapsTriggered"] = float64(h.triggered)
	}
	h.darts.report(s, s["RotationSeconds"])

	if h.waitForFire {
		s["FireDetonations"] = h.fireDetonations
	}

}

func (h *hazardState) reportElectric(s map[string]float64) {
	h.electric.reportSupports(s)
	if h.voltaic.uptime > 0 {
		s["VoltaicSeconds"] = h.voltaic.uptime
	}
	if h.electric.threshold > 0 {
		s["Electrocutions"] = h.electric.count
		s["ElectrocutionsConsumed"] = h.electric.consumed
		s["ElectrocutionBuildupPct"] = 100 * h.electric.amount / h.electric.threshold
	}
}
