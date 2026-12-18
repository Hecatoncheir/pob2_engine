package engine

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

// Одинаковый набор начальных состояний генератора нужен для воспроизводимого
// сравнения двух предметов или поддержек. Лимит событий действует на каждый бой.
const stormTrials = 128
const timeEpsilon = 1e-9

type moment struct {
	at  float64
	run func()
}
type stormRun struct {
	khatal                                       khatalClock
	shieldNow, lastHit, rechargeAt, targetDamage float64
	rainPower                                    float64
	dead, opening                                bool
	buildup, electrocutedUntil                   float64
	*stormPlan
	f                                                                      fight
	rng                                                                    *rand.Rand
	out                                                                    map[string]float64
	events                                                                 []moment
	fields                                                                 []stormOrb
	buffs                                                                  []stormDebuff
	infusions                                                              []float64
	lastOrb, nextBolt, nextStorm, nextMana, wetUntil, rainUntil, rainReady float64
	critUntil, shockUntil, remnantUntil, infusedUntil                      float64
	nextLiving, nextStatic, staticUntil                                    float64
	bolts, orbCasts, current                                               int
	ready                                                                  map[*stormSkill]float64
}

func (p *stormPlan) simulate(ctx context.Context, r *calculation.Result) error {
	total := map[string]float64{}
	for i := range stormTrials {
		if err := ctx.Err(); err != nil {
			return err
		}
		run := stormRun{stormPlan: p, f: p.start, rng: rand.New(rand.NewPCG(27353744, uint64(i+1))), out: map[string]float64{}, ready: map[*stormSkill]float64{}}
		run.f.skipLog = i != 0
		if !run.play() {
			warn(r, "rotation", "Превышен предел числа событий. Сократите длительность боя.")
			return nil
		}
		if i == 0 {
			run.f.finishLog(r, true, nil)
		}
		for k, v := range run.out {
			total[k] += v / stormTrials
		}
	}
	for k, v := range total {
		r.Stats[k] = v
	}
	p.report(r)
	return nil
}

func (p *stormPlan) report(r *calculation.Result) {
	s := r.Stats
	p.reportGroups(s)
	p.reportConditions(r)
}

func (p *stormPlan) reportGroups(s map[string]float64) {
	if s["EnemyHitPool"] > 0 {
		s["TargetKillPct"] += 0
		if s["TargetKillPct"] > 0 {
			s["TargetKillSeconds"] *= 100 / s["TargetKillPct"]
		}
	}
	s["StormTrials"] = stormTrials
	s["FullDPS"] += 0
	s["FullHitDPS"] = s["FullDPS"]
	s["FullDotDPS"], s["FullAilmentDPS"] = 0, 0
	if p.orb != nil {
		s["OrbLimit"] = float64(p.orb.limit())
	}
	if p.bolt != nil {
		if p.bolt.index == 0 {
			s["ChoirBoltDPS"] += 0
			s["ChoirBoltUses"] += 0
			s["ChoirBoltTriggeredCasts"] += 0
		}
		s["ChoirBoltLevel"] = float64(p.bolt.level)
	}
	if p.rain != nil {
		s["RainCoveragePct"] = 100 * p.rainCoverage
	}
	if p.storm != nil {
		s[p.storm.prefix+"TriggeredCasts"] += 0
		s["ElementalStormLevel"] = float64(p.storm.level)
		s["ElementalStormDPS"] = s[p.storm.prefix+"DPS"]
	}
	for _, g := range append(slices.Clone(p.direct), p.rain, p.orb, p.storm, p.bolt) {
		if g == nil || g.index < 1 {
			continue
		}
		s[g.prefix+"Level"] = float64(g.level)
		s[g.prefix+"ManaCost"] = g.damage.Stats["ManaCost"]
		s[g.prefix+"DPS"] += 0
		s[g.prefix+"Uses"] += 0
		s["DPSGroups"]++
	}
	if g := p.start.hollowBell.hit; g != nil {
		prefix := fmt.Sprintf("Group%d", g.index)
		s[prefix+"ManaCost"] = g.damage.Stats["ManaCost"]
		s[prefix+"DPS"] += 0
		s[prefix+"Uses"] += 0
		s[prefix+"Strikes"] += 0
		s["TriggeredDPS"] += 0
		s["DPSGroups"]++
	}
	s["RotationManaRegenerated"] = max(0, s["RotationManaRegenerated"]-s["RemnantManaRestored"])
	if len(p.static) > 0 {
		s["StaticShocksDPS"] += 0
	}
	if len(p.living) > 0 {
		s["LivingLightningDPS"] += 0
	}
}

func (p *stormPlan) reportConditions(r *calculation.Result) {
	s := r.Stats
	assumption(r, "FullDPS", fmt.Sprintf("Одна цель, среднее за %d боёв. В начале печати заполнены. Приоритет умений задаётся в условиях. Срабатывания и повторы не занимают отдельного действия. Позиция, попадания Грозы и подбор сгустков задаются в условиях.", stormTrials))
	if p.start.hollowBell.hit != nil {
		assumption(r, "rotation.hollow", "В ротации грозы для волн колокола учитывается прямой урон, в том числе действующий шок цели. Состояния, оглушение и похищение от самих волн здесь остаются вне расчёта.")
	}
	if _, known := p.target.Chance["Shock"]; p.target.Threshold == 0 && !known && len(p.static) > 0 {
		if p.target.Shocked {
			missing(r, "enemyAilmentThreshold", "Для «Статического шока» укажите порог состояний или шанс наложить шок. Уже имеющийся шок цели не заменяет новое наложение.")
		}
		diagnostic(r, "info", "rotation.static", "«Статический шок» срабатывает, когда поддерживаемое умение накладывает шок или электризацию. Гарантия сферы не переносится на Цепь молний.")
	}
	if p.electrocution && p.electrocutionThreshold <= 0 {
		missing(r, "electrocutionThreshold", "Учтён урон для накопления электризации. Чтобы рассчитать срабатывания, укажите в условиях урон до электризации цели.")
	}
	if s["ResourceMisses"] > 0 {
		diagnostic(r, "resource", "rotation.cost", "Часть применений пропущена из-за нехватки ресурсов.")
	}
}

func (b *stormRun) play() bool {
	if k := b.f.hazards.kills; k.interval > 0 {
		b.after(k.next, b.kill)
	}
	b.beginDefence()
	b.castNext()
	for len(b.events) > 0 && b.f.steps < eventLimit && !b.dead {
		e := b.events[0]
		b.events = b.events[1:]
		b.advance(e.at)
		e.run()
		b.f.steps++
	}
	if b.f.steps >= eventLimit {
		return false
	}
	if !b.dead {
		b.advance(b.f.seconds)
	}
	b.out["LifeUnreserved"] = b.stats["LifeUnreserved"]
	if b.snapshots != nil && b.f.sacrifice.cost > 0 {
		b.f.sacrifice.current = b.shieldNow
	}
	b.f.report(b.out)
	delete(b.out, "LifeUnreserved")
	if b.snapshots != nil {
		b.out["RotationShieldRemaining"] = b.shieldNow
		if b.dead {
			b.out["CharacterDeathPct"] = 100
			b.out["RotationLifeRemaining"] = 0
		}
	}
	return true
}

func (b *stormRun) kill() {
	k := &b.f.hazards.kills
	k.process(&b.f)
	b.after(k.interval, b.kill)
}

func (b *stormRun) sacrifice(g *damageGroup) float64 {
	v := &b.f.sacrifice
	if b.snapshots == nil || v.cost == 0 {
		return b.f.sacrificeForSpell(g)
	}
	// В бою с входящими ударами источник щита один для защиты и жертвы.
	v.current = b.shieldNow
	boost := v.cast(g, b.f.now)
	if v.current < b.shieldNow && g.bonus("SacrificeKeepsRecharge") == 0 {
		b.rechargeAt = b.f.now + b.stats["EnergyShieldRechargeDelay"]
	}
	before := b.shieldNow
	b.shieldNow = v.current
	b.f.lostFullShield(before)
	return boost
}

func (b *stormRun) after(delay float64, run func()) {
	at := b.f.now + delay
	if at > b.f.seconds+timeEpsilon {
		return
	}
	// Стабильный порядок одновременных событий.
	i, _ := slices.BinarySearchFunc(b.events, math.Nextafter(at, math.Inf(1)), func(m moment, at float64) int { return cmp.Compare(m.at, at) })
	b.events = slices.Insert(b.events, i, moment{min(at, b.f.seconds), run})
}

func (b *stormRun) advance(at float64) {
	b.tickEffects(at)
	shock, exposure := b.effects()
	if shock > 0 {
		b.out["RotationShockUptimePct"] += (at - b.f.now) * 100 / b.f.seconds
	}
	if exposure > 0 {
		b.out["ExposureUptimePct"] += (at - b.f.now) * 100 / b.f.seconds
	}
	b.f.mana.regen = b.start.mana.regen
	b.f.life.regen = b.start.life.regen
	if b.f.now < b.shockUntil {
		b.f.mana.regen *= 1 + b.effectsByStat["RecentShockMana"]/max(1, 100+b.stats["ManaRegenRatePct"])
	}
	if b.f.now < b.remnantUntil {
		b.f.mana.regen *= 1 + b.effectsByStat["RecentRemnantMana"]*b.stats["Mana"]/100/max(1, b.effectsByStat["BaseManaRegen"])
		b.f.life.regen += b.effectsByStat["RecentRemnantLife"] * b.stats["Life"] / 100
	}
	b.f.advance(at)
}

func (b *stormRun) nextField(now float64) *stormSkill {
	orb := b.orb != nil && len(b.fields) == 0 && (b.orbCasts == 0 || b.autoRefresh)
	if orb && b.order == "orbsFirst" {
		return b.orb
	}
	if b.rain != nil && b.rainUntil <= now+timeEpsilon {
		return b.rain
	}
	if orb {
		return b.orb
	}
	return nil
}

func (b *stormRun) nextSkill() *stormSkill {
	now := b.f.now
	if !b.opening && b.order == "directFirst" && len(b.direct) > 0 {
		b.opening = true
		return b.direct[0]
	}
	if action := b.nextField(now); action != nil {
		return action
	}
	for range b.direct {
		s := b.direct[b.current]
		b.current = (b.current + 1) % len(b.direct)
		if b.ready[s] <= now+timeEpsilon {
			return s
		}
	}
	return nil
}

func (b *stormRun) castNext() {
	if b.f.now+timeEpsilon >= b.f.seconds {
		return
	}
	s := b.nextSkill()
	if s == nil {
		b.waitForSkill()
		return
	}
	speed := s.damage.Stats["Speed"]
	extra := b.f.charges.speedBonus(s.damageGroup)
	if b.f.now < b.critUntil {
		extra += b.effectsByStat["RecentCritCast"]
	}
	speed *= 1 + extra/max(1, s.castInc)
	cast := 1 / speed
	if cast <= 0 || b.f.now+cast > b.f.seconds+timeEpsilon {
		return
	}
	if !b.f.pay(s.damageGroup) {
		b.after(cast, b.castNext)
		return
	}
	apparition := b.f.apparition(s.damageGroup)
	power := b.sacrifice(s.damageGroup)
	b.ready[s] = b.f.now + b.stormCooldown(s)
	infused := s.id == arcID && s.bonus("KeepInfusion")+s.bonus("KeepLightningInfusion") == 0 && b.consume()
	b.after(cast, func() {
		b.out[s.prefix+"Uses"]++
		b.complete(s, infused, cast, power)
		if apparition {
			b.castApparition(s, cast)
		}
		b.after(0, b.castNext)
	})
}

func (b *stormRun) castApparition(s *stormSkill, cast float64) {
	if s == b.orb {
		b.place(cast, 1)
	} else {
		b.hit(s, 1, false)
	}
}

func (b *stormRun) waitForSkill() {
	next := b.f.seconds
	if len(b.events) > 0 {
		next = b.events[0].at
	}
	for _, at := range b.ready {
		if at > b.f.now {
			next = min(next, at)
		}
	}
	b.after(next-b.f.now, b.castNext)
}

func (b *stormRun) complete(s *stormSkill, infused bool, cast, power float64) {
	switch s {
	case b.rain:
		b.rainPower = power
		b.rainUntil = b.f.now + s.damage.Stats["Duration"]
		b.wetUntil = b.rainUntil + 2
		b.after(.35, b.rainHit)
		b.discharge()
	case b.orb:
		b.place(cast, power)
	default:
		factor := 1.0
		if infused {
			factor = 2
		}
		b.hit(s, factor*power, true)
		b.discharge()
	}
}

// Частота ударов Грозы в таблице 350 ± 150 мс. По одной цели новое
// попадание разрешено лишь через 500 мс после предыдущего.
func (b *stormRun) rainHit() {
	if b.f.now >= b.rainUntil {
		return
	}
	if b.f.now >= b.rainReady && b.roll(b.rainCoverage) {
		b.hit(b.rain, b.rainPower, true)
		b.rainReady = b.f.now + .5
	}
	b.after(.2+.3*b.rng.Float64(), b.rainHit)
}

type stormOrb struct {
	power, expires, next float64
	charges              int
}

func (s *stormSkill) limit() int {
	limit := 1 + int(s.bonus("ElementalLimit")+s.bonus("OrbLimit"))
	if s.bonus("DoubleOrbLimit") > 0 {
		limit *= 2
	}
	return limit
}

func (b *stormRun) place(cast, boost float64) {
	s := b.orb
	seals := int(s.bonus("Seals"))
	if b.orbCasts > 0 && seals > 0 {
		interval := cast * s.bonus("SealInterval") / (100 + s.bonus("SealFrequency"))
		seals = min(seals, int((b.f.now-b.lastOrb+timeEpsilon)/interval))
	}
	b.orbCasts++
	b.lastOrb = b.f.now
	b.out["UnleashRepeats"] += float64(seals)
	b.out["OrbsCreated"] += float64(1 + seals)
	limit := s.limit()
	for i := 0; i <= seals; i++ {
		power := 1.0
		if i > 0 {
			power += s.bonus("RepeatDamage") / 100
		}
		b.fields = append(b.fields, stormOrb{power * boost, b.f.now + s.damage.Stats["Duration"], b.f.now + 4, 6})
		if len(b.fields) > limit {
			b.fields = b.fields[1:]
		}
	}
	b.out["PeakOrbs"] = max(b.out["PeakOrbs"], float64(len(b.fields)))
	b.after(4, b.periodic)
	b.after(s.damage.Stats["Duration"], b.periodic)
}
func (b *stormRun) periodic() { b.pulse(false) }
func (b *stormRun) discharge() {
	if !b.outside {
		b.pulse(true)
	}
}
func (b *stormRun) pulse(manual bool) {
	active := b.fields[:0]
	for _, orb := range b.fields {
		expired := orb.expires <= b.f.now+timeEpsilon
		if !expired && (manual || orb.next <= b.f.now+timeEpsilon) {
			b.hit(b.orb, orb.power, true)
			orb.charges--
			b.out["OrbDischarges"]++
			if !manual {
				orb.next += 4
				b.after(4, b.periodic)
			}
		}
		if expired || orb.charges == 0 {
			b.collect(false)
			continue
		}
		active = append(active, orb)
	}
	b.fields = active
}
