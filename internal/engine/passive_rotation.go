package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Окна вероятностных усилений хранят попытки, а не среднее число
// срабатываний. Два наложения обновляют время, не удваивая бонус.
type procWindow []struct{ end, chance float64 }

func (w *procWindow) add(end, p float64) {
	if p > 0 {
		*w = append(*w, struct{ end, chance float64 }{end, min(1, p)})
	}
}

func (w *procWindow) probability(at float64) float64 {
	for len(*w) > 0 && (*w)[0].end <= at+timeEpsilon {
		*w = (*w)[1:]
	}
	miss := 1.
	for _, pulse := range *w {
		miss *= 1 - pulse.chance
	}
	return 1 - miss
}

type passiveFight struct {
	affinity                                                          affinityRotation
	nextRegenPulse                                                    float64
	killResources                                                     map[string]float64
	bounty, bountyLate                                                float64
	delayedBounties                                                   int
	effects                                                           combatWindows
	stats                                                             map[string]float64
	surge, intimidate                                                 procWindow
	surgeLife                                                         bool
	surgeEffect                                                       float64
	surgeOnCrit, intimidateChance, intimidatePct                      float64
	window, killRate, perKill, killRage, axeChance, killBuff, totemAt float64
	kills, slams                                                      int
	stunRegen                                                         float64
	canRecover, rage                                                  bool
}

func (f *fight) openPassives(m build.Model, r *calculation.Result, groups []*damageGroup) {
	if len(groups) == 0 {
		return
	}
	p := &f.passive
	p.stats = r.Stats
	f.prepareBounty(r.Modifiers)
	p.windows(m, r.Modifiers)
	base := func(k string) float64 { return r.Modifiers.Resolve(k, nil).Base }
	active := func(k string) bool { return m.Config[k].Value == "true" }
	p.canRecover = base("VaalPact")+base("LockLife") == 0
	if p.canRecover && base("PeriodicLifeFromRegen") > 0 {
		p.nextRegenPulse = 4
	}
	if active("stunned") && p.canRecover {
		p.stunRegen = base("StunRegen") * p.stats["Life"] / 100
	}
	p.totemAt = math.Inf(1)
	if base("SprintOnslaught") > 0 && !active("sprinting") && configured(m, "sprintBeforeCombat", 0) >= 4 {
		p.stats["SprintOnslaughtSeconds"] = 4
	}
	if delay := base("TotemOnslaughtDelay"); delay > 0 && active("hasTotem") {
		p.totemAt = max(0, delay-configured(m, "totemAge", 0))
	}
	if !active("intimidated") {
		p.intimidateChance = base("IntimidateChance") / 100
		p.intimidatePct = r.Modifiers.Resolve("IntimidateEffect", nil).Apply(10, modifier.Exact)
	}
	if p.stats["ArcaneSurge"] == 0 {
		p.surgeLife = base("SurgeLifeInstead") > 0
		p.surgeEffect = r.Modifiers.Resolve("ArcaneSurgeEffect", nil).Increased / 100
		p.surgeOnCrit = base("SurgeOnCrit") / 100
	}
	if active("rareStun") {
		p.window = max(0, base("AncestralWindow")-configured(m, "stunElapsed", 0))
	}
	if n := configured(m, "baseKills", 0); n > 0 && f.seconds > 0 {
		p.killRate = min(n, 1000) / f.seconds
		p.killBuff = base("BoostedOnslaught")
		p.axeChance = min(1, base("AxeOnslaught")/100)
		p.killRage = base("RageOnKill")
		if configured(m, "trapKillsPerSecond", 0) == 0 && p.canRecover {
			p.perKill = p.stats["LifeRecoveryOnKill"]
		}
	}
	p.rage = base("RageOnHit")+base("RageWhenHit")+base("RageOnTotem")+base("LifeFlaskRage")+base("HumanRageHeal")+p.killRage > 0
	for _, g := range groups {
		if g.bonus("RageOnMeleeHit")+g.bonus("UsesRage")+g.bonus("FangDurationMS")+g.bonus("RageFromDamage") > 0 {
			p.rage = true
			break
		}
	}
	if p.rage && f.rage.cap == 0 {
		f.rage.cap = 30 + base("MaxRageBonus")
		f.rage.current = min(f.rage.cap, configured(m, "currentRage", 0))
	}
	f.openingResources(m, groups[0], base, active)
}

func (f *fight) openingResources(m build.Model, g *damageGroup, base func(string) float64, active func(string) bool) {
	heal := func(pct float64) {
		if f.passive.canRecover {
			f.life.restore(f.passive.stats["Life"] * pct / 100)
		}
	}
	if active("infusionUsed") {
		f.charges.grant(0, g, power, base("PowerOnInfusion"))
	}
	if active("rareStun") {
		f.charges.grant(0, g, endurance, base("EnduranceOnStun"))
		heal(base("LifeOnHeavyStun"))
	}
	if active("usingBanner") {
		heal(base("LifeOnBanner"))
		f.mana.restore(f.passive.stats["Mana"] * base("ManaOnBanner") / 100)
	}
	if active("manaFlaskUsed") {
		heal(base("ManaFlaskLife"))
	}
	if active("lifeFlaskUsed") {
		f.rage.restore(base("LifeFlaskRage"))
	}
	f.rage.restore(configured(m, "summonedTotems", 0) * base("RageOnTotem"))
	if active("humanRecently") && base("HumanRageHeal") > 0 {
		heal(f.rage.current * base("HumanRageHeal"))
		f.rage.spend(f.rage.current)
	}
	if active("flagCharmed") && base("NoCharm") == 0 {
		cost := f.passive.stats["Mana"] * base("ManaCharmCost") / 100
		if cost > 0 && f.mana.current >= cost {
			f.mana.spend(cost)
			f.passive.stats["CharmManaSpent"] = cost
		}
	}
}

// Убийства с заданным числом за бой распределены равномерно.
// Похищение и восстановление от ловушек уже учитывает killEvents.
func (f *fight) passiveAdvance(to float64) {
	p := &f.passive
	if p.stats == nil {
		return
	}
	f.regenPulse(to)
	if p.stunRegen > 0 && f.now < 1 {
		f.life.restore((min(to, 1) - f.now) * p.stunRegen)
	}
	if end := p.effects.elementUntil; end > f.now {
		p.stats["ElementalArchonSeconds"] += min(to, end) - f.now
	}
	if p.effects.commandChance > 0 {
		p.stats["UndeathArchonExpectedSeconds"] += p.effects.commandSeconds(f.now, to)
	}
	if len(p.surge) > 0 || p.surgeOnCrit > 0 {
		uptime := p.surge.expectedSeconds(f.now, to)
		p.stats["ArcaneSurgeExpectedSeconds"] += uptime
		pool := &f.mana
		if p.surgeLife {
			pool = &f.life
		}
		pool.restore(uptime * pool.regen * .2 * (1 + p.surgeEffect))
	}
	for p.kills < int(math.Floor(to*p.killRate+timeEpsilon)) {
		p.kills++
		f.playerKill(to)
	}
	if p.bountyLate > 0 {
		f.delayedRepeat(to)
		for p.delayedBounties < int(math.Floor((to-4)*p.killRate+timeEpsilon)) {
			p.delayedBounties++
			f.awardKill(p.bountyLate, false)
		}
	}
}

func (f *fight) passivePeriod(g *damageGroup, cast float64) float64 {
	p := &f.passive
	if p.stats == nil {
		return cast
	}
	spell := clientmeta.IsSpell(g.id)
	bonus := p.affinitySpeed(g, f.now)
	if f.rage.current < f.rage.cap {
		bonus += g.damage.Mods.Resolve("SpeedBelowMaxRage", nil).Increased
	}
	if spell {
		bonus += 15 * (1 + p.surgeEffect) * p.surge.probability(f.now)
	}
	if !g.minion {
		bonus += 20 * p.onslaughtAt(f.now)
	}
	if p.effects.sandSpeed > 0 && f.now >= p.effects.sandEnd {
		bonus -= p.effects.sandSpeed
	}
	if bonus == 0 {
		return cast
	}
	inc := g.damage.Mods.Resolve("Speed", modifier.Scope{"spell": spell, "attack": !spell}).Increased
	return cast * max(1, 100+inc) / max(1, 100+inc+bonus)
}

func (p *passiveFight) onslaughtAt(at float64) float64 {
	if at >= p.totemAt || at < p.stats["SprintOnslaughtSeconds"] {
		return 1
	}
	if p.killRate == 0 || p.kills == 0 {
		return 0
	}
	if p.killBuff > 0 && at < float64(p.kills)/p.killRate+p.killBuff {
		return 1
	}
	available := p.kills - int(math.Floor(max(0, at-4)*p.killRate))
	return 1 - math.Pow(1-p.axeChance, float64(max(0, available)))
}

func (f *fight) passiveHit(g *damageGroup, scale float64) float64 {
	p := &f.passive
	if p.stats == nil || g.minion {
		return scale
	}
	hit := 1.
	if v, ok := g.damage.Stats["HitChance"]; ok {
		hit = v / 100
	}
	if pct := p.stats["AffinityBonus.DamagePerCooldown"]; pct > 0 {
		inc := g.damage.Stats["IncreasedDamage"]
		scale *= 1 + pct*affinityActiveAt(p.affinity.cooldowns, f.now)/max(1, 100+inc)
	}
	scale = f.attrition(g, scale)
	if f.gains.projectileWeakness > 0 && clientmeta.HasTag(g.id, "Attack") && clientmeta.HasTag(g.id, "Projectile") {
		scale *= 1 + f.gains.projectileWeakness/100
	}
	crit := g.damage.Stats["CritChance"]
	weakness := presenceWeakness(p.stats, f.now, p.effects.weakness)
	if f.now < f.gems.orders.weakUntil {
		weakness = min(10, weakness+f.gems.orders.weakness)
	}
	if weakness > 0 && crit > 0 {
		bonus := g.damage.Stats["CritBonus"] / 100
		increased := min(100, crit+weakness)
		scale *= (100 + increased*bonus) / max(.01, 100+crit*bonus)
		crit = increased
	}
	p.surge.add(f.now+8, hit*crit/100*p.surgeOnCrit)
	scale = f.intimidateHit(hit, scale)
	return p.archonHit(g, f.now, scale)
}

// KeywordPopups, Echo, клиент 27398086.
const echoFactor = .5

func (f *fight) ancestor(g *damageGroup, factor float64) float64 {
	p := &f.passive
	if p.stats == nil || g.automatic || !clientmeta.HasTag(g.id, "Attack") {
		return factor
	}
	periodic := g.periodicBoost(f.now)
	boost := f.nextParryBoost(g) || periodic || p.window > f.now || f.kaomBoost(g)
	p.window = 0
	if clientmeta.HasTag(g.id, "Slam") {
		p.slams++
		boost = boost || g.bonus("AlternateSlam") > 0 && p.slams%2 == 0
	}
	if !boost {
		return factor
	}
	p.stats["AncestralBoosts"]++
	if clientmeta.HasTag(g.id, "Strike") {
		f.extraStrike(g, factor*echoFactor)
		f.extraStrike(g, factor*echoFactor)
		return factor
	}
	if periodic && g.bonus("DoubleAncestor") > 0 {
		return factor * 1.6
	}
	return factor * 1.3
}

func (f *fight) intimidateHit(hit, scale float64) float64 {
	p := &f.passive
	if p.intimidateChance > 0 || f.now < f.gems.finishing.intimidated.end {
		active := p.intimidate.probability(f.now)
		if f.now < f.gems.finishing.intimidated.end {
			active = 1
		}
		scale *= 1 + active*p.intimidatePct/100
		p.stats["IntimidatedExpectedHits"] += hit * active
		p.intimidate.add(f.now+4, p.intimidateChance*hit)
	}

	return scale
}

// UniqueRecoverLifeBasedOnRegen1. Полные порции по 30 здоровья в минуту
// определяются в момент восстановления. Пульс сам не увеличивает регенерацию.
func (f *fight) regenPulse(to float64) {
	p := &f.passive
	if p.nextRegenPulse == 0 || to < p.nextRegenPulse {
		return
	}
	p.nextRegenPulse += 4
	amount := 4 * math.Floor(max(0, f.life.regen)*2)
	before := f.life.current
	f.life.restore(amount)
	p.stats["PeriodicLifePulses"]++
	p.stats["PeriodicLifeRecovered"] += f.life.current - before
}
