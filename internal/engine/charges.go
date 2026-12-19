package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	power = iota
	frenzy
	endurance
)

var chargeNames = [3]string{"Power", "Frenzy", "Endurance"}

// В расчёте используются только целые заряды. Дробные вероятности
// накапливаем до следующей единицы, чтобы повторный расчёт был воспроизводим.
type remainder float64

func (r *remainder) take(expected float64) float64 {
	v := float64(*r) + expected
	whole := math.Floor(v + 1e-9)
	*r = remainder(max(0, v-whole))
	return whole
}

type chargePool struct {
	nextDeflect, deflectPeriod                   float64
	lastSpent                                    float64
	limit, duration, current, initial, expires   float64
	gained, spent, expired, kept, wasted, missed float64
	gainRate, spendRate, incoming, outgoing      float64
	paused                                       bool
}

type chargeSet struct {
	upkeep                                  chargeUpkeep
	mana                                    *poolBudget
	maxMana                                 float64
	surge                                   surgeState
	chaosSurge                              surgeState
	now                                     float64
	pools                                   [3]chargePool
	primed                                  bool
	rank                                    int
	enemyPower, frenzyCooldown, frenzyReady float64
}

func (c *chargeSet) setup(m build.Model, r *calculation.Result, groups []*damageGroup) {
	c.surge.setup(m, r)
	c.chaosSurge.setupChaos(m, r)
	c.upkeep = newChargeUpkeep(r.Stats)
	c.pools[frenzy].nextDeflect = r.Stats["StyleFirstDeflect"]
	c.pools[frenzy].deflectPeriod = r.Stats["StyleDeflectPeriod"]
	c.primed = m.Config["enemyPrimedForStun"].Value == "true"
	c.enemyPower = configured(m, "enemyPower", 1)
	if m.Config["enemyRare"].Value == "true" {
		c.rank = 1
	}
	if m.Config["enemyUnique"].Value == "true" {
		c.rank = 2
	}
	var requested float64
	for _, g := range groups {
		requested += g.damage.Stats["EmpoweredZombies"]
	}
	for i, tag := range chargeNames {
		key := strings.ToLower(tag[:1]) + tag[1:]
		start := 0.0
		if i == power {
			start = requested
		}
		p := &c.pools[i]
		rules := clientmeta.Recovery()
		p.limit = max(0, r.Modifiers.Resolve("Max"+tag+"Charges", nil).Apply(rules.ChargeLimit, modifier.Floor))
		p.duration = r.Modifiers.Resolve(tag+"ChargeDuration", nil).Apply(rules.ChargeSeconds, modifier.Exact)
		p.gainRate = configured(m, key+"ChargeRate", 0)
		p.spendRate = configured(m, key+"SpendRate", 0)
		amount := configured(m, key+"Charges", start)
		if amount > p.limit {
			warn(r, "config."+key+"Charges", "Начальное число зарядов ограничено максимумом персонажа.")
		}
		p.initial = min(amount, p.limit)
		p.current, p.expires = p.initial, p.duration
	}
}

func (p *chargePool) expire(now float64) {
	if now+1e-9 >= p.expires {
		p.expired += p.current
		p.current = 0
	}
}

func (p *chargePool) add(now, n float64) {
	if n <= 0 || p.paused {
		return
	}
	p.expire(now)
	gained := min(n, p.limit-p.current)
	p.gained += gained
	p.wasted += n - gained
	p.current += gained
	p.expires = now + p.duration
}

func (p *chargePool) spend(n, keep float64) {
	p.current -= n - keep
	p.spent += n - keep
	p.kept += keep
}

func nextCharge(count, rate float64) float64 {
	if rate <= 0 {
		return math.Inf(1)
	}
	return (count + 1) / rate
}

func (p *chargePool) advance(now float64) { p.advanceWithSpend(now, nil) }

func (p *chargePool) advanceWithSpend(now float64, onSpend func(float64, float64)) {
	for {
		gain, use := nextCharge(p.incoming, p.gainRate), nextCharge(p.outgoing, p.spendRate)
		if p.deflectPeriod > 0 && p.nextDeflect <= min(gain, use, now+timeEpsilon) {
			p.add(p.nextDeflect, 1)
			p.nextDeflect += p.deflectPeriod
			continue
		}
		if min(gain, use) > now+1e-9 {
			break
		}
		if gain <= use {
			p.incoming++
			p.add(gain, 1)
			continue
		}
		p.outgoing++
		p.expire(use)
		if p.current <= 0 {
			p.missed++
			continue
		}
		p.spend(1, 0)
		p.lastSpent = use
		if onSpend != nil {
			onSpend(use, 1)
		}
	}
	p.expire(now)
}

func (c *chargeSet) advance(now float64) {
	c.now = now
	c.upkeepUntil(now)
	c.advancePools(now)
	c.surge.expire(now)
	c.chaosSurge.expire(now)
}

func (c *chargeSet) advancePools(now float64) {
	for i := range c.pools {
		c.pools[i].advanceWithSpend(now, c.gainSurges)
	}
}

func (c *chargeSet) gainSurges(at, n float64) {
	c.surge.gain(at, n)
	// Mods.UniqueChaosInfusionFromCharge1 клиента 27491293.
	c.chaosSurge.gain(at, n*2)
}

func (c *chargeSet) report(s map[string]float64) {
	c.upkeep.report(s)
	for i, tag := range chargeNames {
		p := c.pools[i]
		key := tag + "Charges"
		s["Max"+key] = p.limit
		s[key+"Initial"] = p.initial
		s[key+"Gained"] = p.gained
		s[key+"Spent"] = p.spent
		if p.spent > 0 {
			s[key+"LastSpent"] = p.lastSpent
		}
		s[key+"Saved"] = p.kept
		s[key+"Expired"] = p.expired
		s[key+"Overflow"] = p.wasted
		s[key+"Missing"] = p.missed
		s[key+"Remaining"] = p.current
	}
}

func (c *chargeSet) frozen(now float64) {
	if c.frenzyCooldown > 0 && now+1e-9 >= c.frenzyReady {
		c.pools[frenzy].add(now, 1)
		c.frenzyReady = now + c.frenzyCooldown
	}
}

type chargeEffects struct {
	grenade, frenzyDouble, echo, maxRage      remainder
	specific                                  [3]remainder
	extra, random, keep, twice, stun, success remainder
	next                                      int
}

func (g *damageGroup) bonus(key string) float64 { return g.damage.Mods.Resolve(key, nil).Base }

func (c *chargeSet) grant(now float64, g *damageGroup, kind int, n float64) {
	if n <= 0 || g.bonus("No"+chargeNames[kind]) > 0 {
		return
	}
	if g.bonus("RotateCharges") > 0 {
		kind = map[int]int{frenzy: power, power: endurance, endurance: frenzy}[kind]
	}
	if g.bonus("ShareCharges") > 0 {
		g.damage.Stats["Ally"+chargeNames[kind]+"Charges"] += n
		return
	}
	e := &g.effects
	extra := e.specific[kind].take(g.bonus("Extra"+chargeNames[kind]+"Charge") / 100)
	c.award(g, kind, now, n+extra+e.extra.take(g.bonus("ExtraCharge")/100))
	if e.random.take(g.bonus("RandomCharge")/100) > 0 {
		c.award(g, e.next, now, 1)
		e.next = (e.next + 1) % len(c.pools)
	}
}

func (c *chargeSet) onHit(now float64, g *damageGroup) {
	chance, ok := g.damage.Stats["HitChance"]
	if ok && g.effects.success.take(chance/100) == 0 {
		return
	}
	if g.charge.Kind == "shock" && g.damage.Target.Shocked && g.variant == 2 {
		c.grant(now, g, power, 1)
	}
	if c.primed && g.charge.Kind == "stun" {
		c.grant(now, g, endurance, g.charge.Grants[c.rank])
	}
}

func (c *chargeSet) consume(g *damageGroup, kind int, limit float64) float64 {
	p := &c.pools[kind]
	if g.bonus("NoChargeSpend") > 0 {
		return 0
	}
	n := min(limit, p.current)
	if n == 0 {
		p.missed++
		return 0
	}
	saved := g.effects.keep.take(n * min(100, g.bonus("KeepCharge")+g.bonus("RetainChargeChance")) / 100)
	p.spend(n, min(n, saved))
	if n > saved {
		p.lastSpent = c.now
	}
	c.gainSurges(c.now, n)
	g.chargedUses++
	if kind == power {
		if c.mana != nil {
			c.mana.restore(n * c.maxMana * g.bonus("ManaOnPowerSpent") / 100)
		}
		n += g.bonus("ExtraPowerSpent")
	}
	if kind == frenzy {
		n += g.effects.frenzyDouble.take(n * g.bonus("DoubleFrenzyEffectChance") / 100)
	}
	return n
}

// Двойник сотворяет те же чары без дополнительной оплаты и времени
// персонажа. Проверка выполняется только для первичного ручного действия.
func (f *fight) apparition(g *damageGroup) bool {
	if g.bonus("ApparitionOnCast") == 0 || f.charges.pools[power].current < 1 || g.automatic || g.damage.Stats["Cooldown"] > 0 {
		return false
	}
	if !clientmeta.IsSpell(g.id) || clientmeta.HasTag(g.id, "Channel") || clientmeta.HasTag(g.id, "Channelling") || clientmeta.HasTag(g.id, "Triggered") || g.charge.Kind != "" {
		return false
	}
	if f.charges.consume(g, power, 1) == 0 {
		return false
	}
	f.apparitions++
	return true
}

type strikePlan struct {
	factor  float64
	repeats int
}

func (c *chargeSet) plan(g *damageGroup) strikePlan {
	action := strikePlan{factor: 1}
	if g.bonus("NoChargeSpend") > 0 {
		for _, p := range c.pools {
			if p.current > 0 {
				action.factor += g.bonus("HeldChargeDamage") / 100
				break
			}
		}
	}
	rule := g.charge
	switch rule.Kind {
	case "eviscerate":
		n := c.consume(g, frenzy, math.Inf(1))
		action.repeats = max(0, int(math.Floor(rule.Repeats*g.enhance(n)))-1)
		if n == 0 {
			action.factor = 0
		}
	case "repeat":
		n := c.consume(g, power, math.Inf(1))
		action.repeats = int(rule.Repeats * g.enhance(n))
	case "volley":
		n := c.consume(g, frenzy, math.Inf(1))
		if n > 0 {
			action.factor = g.chargeMultiplier(n)
			if per := g.bonus("VolleyChains"); per > 0 {
				g.support.volleyChains += n * per
				g.support.volleyUses++
			}
		}
	case "thunder":
		n := c.consume(g, power, math.Inf(1))
		if g.variant == 2 {
			action.factor = g.chargeMultiplier(n)
		} else if a := g.series; a != nil {
			a.spread = min(a.nearby, int(n*a.other.Stats["lightning_strike_base_number_of_projectiles_per_power_charge"]))
			a.ratio = 1
			a.charged = g.chargeMultiplier(n)
		}
	case "shock":
		if g.variant == 2 && !g.damage.Target.Shocked {
			action.factor = 0
		}
	}
	action.factor *= c.powerSpell(g)
	return action
}

// Проверка после собственного расхода умения исключает двойное списание.
func (c *chargeSet) powerSpell(g *damageGroup) float64 {
	bonus := g.bonus("PowerSpellMore")
	if bonus == 0 || g.charge.Kind == "repeat" || g.charge.Kind == "thunder" || !clientmeta.IsSpell(g.id) {
		return 1
	}
	if c.pools[power].current < 1 || c.consume(g, power, 1) == 0 {
		return 1
	}
	return 1 + bonus/100
}

func (g *damageGroup) enhance(n float64) float64 {
	if n > 0 && g.effects.twice.take(g.bonus("DoubleCharge")/100) > 0 {
		return n * 2
	}
	return n
}

func (g *damageGroup) chargeMultiplier(n float64) float64 {
	if n == 0 {
		return 0
	}
	return (1 + g.charge.Charged/100) * (1 + g.enhance(n)*(g.charge.PerCharge+g.damage.Stats["ThunderMorePerCharge"])/100)
}
