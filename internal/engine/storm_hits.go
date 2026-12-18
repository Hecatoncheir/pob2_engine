package engine

import (
	"slices"
	"strconv"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type stormDebuff struct{ end, shock, exposure float64 }

func (b *stormRun) roll(chance float64) bool {
	return chance >= 1 || chance > 0 && b.rng.Float64() < chance
}

func (b *stormRun) effects() (float64, float64) {
	shock, exposure := 0.0, 0.0
	if b.target.Shocked {
		shock = clientmeta.Ailments().ShockPct
	}
	for _, v := range b.buffs {
		if v.end > b.f.now {
			shock = max(shock, v.shock)
			exposure = max(exposure, v.exposure)
		}
	}
	return shock, exposure
}
func (b *stormRun) debuff(duration, shock, exposure float64) {
	b.buffs = slices.DeleteFunc(b.buffs, func(v stormDebuff) bool {
		return v.end <= b.f.now || (v.shock <= shock && v.exposure <= exposure && v.end <= b.f.now+duration)
	})
	b.buffs = append(b.buffs, stormDebuff{b.f.now + duration, shock, exposure})
	b.after(duration, func() {})
}

func (b *stormRun) hit(s *stormSkill, power float64, direct bool) {
	chance, bonus := s.crit, s.critBonus
	if b.f.charges.criticalBonus(s.damageGroup) > 0 {
		pct, effect := b.f.charges.criticalStats(s.damageGroup)
		chance, bonus = pct/100, effect/100
	}
	crit := b.roll(chance)
	shock, exposure := b.effects()
	impact := b.damage(s, crit, bonus, power*(1+shock/100)*(1+s.mysticMore/100), exposure)
	b.addDamage(s, impact, direct)
	lightning := impact.lightning
	if impact.total() > 0 {
		b.f.remnants.hit(&b.f, 1)
	}
	if s.living && lightning > 0 {
		b.livingBolt(s)
	}
	if crit {
		b.ringHollowBell(s, shock, exposure)
		b.critical(direct, shock > 0 || b.electrocutedUntil > b.f.now)
	}
	if b.shocks(s, lightning) {
		b.applyShock(s)
		b.attachStatic(s)
	}
	if b.electrocute(s, lightning) {
		b.attachStatic(s)
	}
}

type stormImpact struct{ lightning, cold, chaos float64 }

func (i stormImpact) total() float64 { return i.lightning + i.cold + i.chaos }

func (b *stormRun) addDamage(s *stormSkill, impact stormImpact, direct bool) {
	damage := impact.total()
	kind := "trigger"
	if direct {
		kind = "hit"
	}
	if e := b.f.record(s.damageGroup, kind, 0, damage); e != nil {
		e.TrialDamage = map[string]float64{"Lightning": impact.lightning, "Cold": impact.cold, "Chaos": impact.chaos}
	}
	b.trackDamage(damage)
	dps := damage / b.f.seconds
	b.out[s.prefix+"Hits"]++
	b.out[s.prefix+"DPS"] += dps
	b.out["FullDPS"] += dps
	if !direct {
		b.out["TriggeredDPS"] += dps
	}
	if s.id == "LivingLightning" || s.id == "StaticShocks" {
		b.out["Group"+strconv.Itoa(s.index)+"DPS"] += dps
	}
}

func (b *stormRun) damage(s *stormSkill, crit bool, bonus, power, exposure float64) stormImpact {
	extra := 0.0
	if b.f.now < b.critUntil {
		extra += b.effectsByStat["RecentCritSpell"]
	}
	if b.f.now < b.shockUntil {
		extra += b.effectsByStat["RecentShockElemental"]
	}
	if b.f.now < b.infusedUntil {
		extra += b.effectsByStat["RecentInfusionSpell"]
	}
	if crit {
		power *= 1 + bonus
	}
	resist := b.target.Resist["Lightning"] - max(0, exposure-b.target.ExposurePct)
	if crit && s.ignoreCrit {
		resist = 0
	}
	adj := b.protection()
	lightning := s.lightning * power * (1 + (extra+adj["lightning"])/max(1, s.lightningInc)) * resistFactor(resist, s.pen)
	cold := s.cold * power * (1 + (extra+adj["cold"])/max(1, s.coldInc)) * resistFactor(b.target.Resist["Cold"], s.coldPen)
	return stormImpact{lightning, cold, b.chaosHit(s, power, adj)}
}

// Дополнительный урон хаосом не участвует в накоплении шока.
// Средний крит уже входит в профиль. Сейчас известен исход самого удара.
func (b *stormRun) chaosHit(s *stormSkill, power float64, adj map[string]float64) float64 {
	average := s.damage.Stats["ChaosAverage"] + s.conduitDelta(b.f.mana.current)
	if average <= 0 {
		return 0
	}
	extra := adj["chaos"]
	if b.f.now < b.critUntil {
		extra += b.effectsByStat["RecentCritSpell"]
	}
	if b.f.now < b.infusedUntil {
		extra += b.effectsByStat["RecentInfusionSpell"]
	}
	base := average / (1 + s.crit*s.critBonus)
	return base * power * (1 + extra/max(1, s.chaosInc)) * resistFactor(b.target.Resist["Chaos"], s.chaosPen)
}

func resistFactor(resist, pen float64) float64 {
	if resist > 0 {
		resist = max(0, resist-pen)
	}
	return 1 - resist/100
}

func (b *stormRun) shocks(s *stormSkill, damage float64) bool {
	if s.noShock || damage <= 0 {
		return false
	}
	wet := b.f.now < b.wetUntil
	if s.wet && wet {
		return true
	}
	if chance, ok := b.target.Chance["Shock"]; ok {
		return b.roll(chance / 100)
	}
	if b.target.Threshold <= 0 {
		return false
	}
	chance := s.shockChance.Apply(damage*100/(b.target.Threshold*clientmeta.Ailments().ShockStep), modifier.Exact) / 100
	if wet {
		chance *= 1 + b.rain.damage.Stats["DrenchedShockMore"]/100
	}
	return b.roll(chance)
}

func (b *stormRun) applyShock(s *stormSkill) {
	b.shockUntil = b.f.now + 4
	b.after(4, func() {})
	b.debuff(s.shockDuration, s.shock, 0)
	if s.shock > 0 {
		b.f.effectWindow("shock", b.f.now, b.f.now+s.shockDuration, 1)
	}
	b.out["ShocksApplied"]++
	if !s.minion {
		siphonRemnant(b.out, "Lightning", 1, b.stats["SiphonLightningChancePct"])
	}
	b.out["PeakShockPct"] = max(b.out["PeakShockPct"], s.shock)
	if duration := s.bonus("ShockExposure"); duration > 0 {
		b.debuff(duration, 0, s.exposure)
		b.out["LightningExposurePct"] = max(b.out["LightningExposurePct"], s.exposure)
	}
}
func (b *stormRun) electrocute(s *stormSkill, lightning float64) bool {
	if !b.electrocution || s.noShock || b.f.now < b.electrocutedUntil || lightning <= 0 {
		return false
	}
	b.out["ElectrocutionDamage"] += lightning
	b.buildup += lightning
	if b.electrocutionThreshold <= 0 || b.buildup < b.electrocutionThreshold {
		return false
	}
	b.buildup = 0
	b.electrocutedUntil = b.f.now + clientmeta.Opponents().Electrocution["ElectrocuteDuration"]/1000
	b.f.effectWindow("electrocute", b.f.now, b.electrocutedUntil, 1)
	b.out["Electrocutions"]++
	return true
}
func (b *stormRun) attachStatic(s *stormSkill) {
	if s.static && b.f.now >= b.nextStatic {
		b.nextStatic = b.f.now + .4
		b.out["StaticShocksProcs"]++
		if b.f.now >= b.staticUntil {
			b.staticPulse(b.static[s.index])
		}
		b.staticUntil = b.f.now + 4
	}
}

// На одной цели одновременно держится только один Статический шок.
// Новое наложение обновляет время действия без добавления второй серии.
func (b *stormRun) staticPulse(s *stormSkill) {
	if s == nil {
		return
	}
	b.after(.65, func() {
		if b.f.now >= b.staticUntil {
			return
		}
		b.hit(s, 1, false)
		b.staticPulse(s)
	})
}

func (b *stormRun) livingBolt(s *stormSkill) {
	child := b.living[s.index]
	if child == nil || b.f.now < b.nextLiving || b.bolts >= int(s.bonus("LivingLimit")) {
		return
	}
	b.nextLiving = b.f.now + .2
	b.bolts++
	b.out["LivingLightningProcs"]++
	for i := range 3 {
		b.after(.14+float64(i)*.25, func() {
			b.hit(child, 1, false)
			if i == 2 {
				b.bolts--
			}
		})
	}
}

func (b *stormRun) critical(direct, affected bool) {
	b.critUntil = b.f.now + 4
	if affected && b.stats["ManaPerRemnant"] > 0 && b.f.now >= b.nextMana {
		b.nextMana = b.f.now + 2
		b.collect(true)
	}
	// Сработавшие чары не начинают новую цепочку срабатываний.
	if !direct {
		return
	}
	if b.trigger(b.bolt, &b.nextBolt) {
		b.hit(b.bolt, 1, false)
	}
	if b.trigger(b.storm, &b.nextStorm) {
		duration := b.storm.damage.Stats["Duration"]
		for i := 1; i <= 200 && float64(i)*.25 <= duration+timeEpsilon; i++ {
			b.after(float64(i)*.25, func() { b.hit(b.storm, 1, false) })
		}
	}
}

func (b *stormRun) trigger(s *stormSkill, ready *float64) bool {
	if s == nil {
		return false
	}
	if b.f.now+timeEpsilon < *ready {
		b.f.blocked++
		return false
	}
	if !b.f.pay(s.damageGroup) {
		if !s.automatic {
			b.f.missedTrigger++
		}
		return false
	}
	*ready = b.f.now + b.stormCooldown(s)
	b.out[s.prefix+"Uses"]++
	b.out[s.prefix+"TriggeredCasts"]++
	b.out["TriggeredCasts"]++
	return true
}

func (b *stormRun) collect(mana bool) {
	if b.skipPickup {
		return
	}
	copies := 1
	if b.roll(b.effectsByStat["AdditionalRemnant"] / 100) {
		copies++
	}
	for range copies {
		b.waitPickup(mana, false)
	}
}

func (b *stormRun) waitPickup(mana, echo bool) {
	take := func() {
		b.pickup(mana)
		if echo {
			b.out["RemnantEchoes"]++
			return
		}
		if wait := b.effectsByStat["RemnantEcho"]; wait > 0 {
			b.after(wait, func() { b.waitPickup(mana, true) })
		}
	}
	if b.delay > 0 {
		b.after(b.delay, take)
		return
	}
	take()
}

func (b *stormRun) pickup(mana bool) {
	b.remnantUntil = b.f.now + 4
	b.after(4, func() {})
	n := 1
	if b.roll(b.effectsByStat["DoubleRemnant"] / 100) {
		n++
	}
	if !b.stormRemnant(mana, float64(n)*b.stats["ManaPerRemnant"]) {
		return
	}
	if mana {
		pool := &b.f.mana
		gained := max(0, min(1.5*pool.cap-pool.current, float64(n)*b.stats["ManaPerRemnant"]))
		pool.current += gained
		pool.recovered += gained
		b.out["RemnantManaRestored"] += gained
		b.out["ManaRemnantsCollected"]++
		return
	}
	b.trimInfusions()
	cap := 3 + int(b.effectsByStat["LightningInfusionLimit"])
	expires := b.f.now + 20*(1+b.effectsByStat["InfusionDuration"]/100)
	for range n {
		b.infusions = append(b.infusions, expires)
	}
	b.infusions = b.infusions[max(0, len(b.infusions)-cap):]
	b.out["LightningRemnantsCollected"]++
}
func (b *stormRun) trimInfusions() {
	for len(b.infusions) > 0 && b.infusions[0] <= b.f.now {
		b.infusions = b.infusions[1:]
	}
}
func (b *stormRun) consume() bool {
	b.trimInfusions()
	if len(b.infusions) == 0 {
		return false
	}
	b.infusions = b.infusions[1:]
	b.infusedUntil = b.f.now + 4
	b.out["InfusedArcs"]++
	return true
}
