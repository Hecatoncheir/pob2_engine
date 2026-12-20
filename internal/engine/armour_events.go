package engine

import (
	"context"
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// На всех участников ротации приходится одна цель. Удары с одинаковой
// отметкой времени обрабатываются в порядке событий, без шага симуляции.
type armourEvents struct {
	armourDebuffs
	overbreak                                 bool
	trackMinions                              bool
	history                                   armourHistory
	base, left, until, last                   float64
	broken, sundered                          bool
	first, breaks, sunders, consumed, expired float64
	brokenTime, sunderedTime                  float64
}

func (a *armourEvents) restore() {
	a.left, a.until = a.base, 0
	a.broken, a.sundered = false, false
	a.effects.Cold, a.effects.Lightning = false, false
}

func (a *armourEvents) advance(now float64) {
	if a.effects.Crushed && now+timeEpsilon >= a.crushUntil {
		a.advanceBreak(a.crushUntil)
		a.effects.Crushed = false
		a.record(a.crushUntil)
	}
	a.advanceBreak(now)
}

func (a *armourEvents) advanceBreak(now float64) {
	a.smeltingSeconds += max(0, now-a.last) * a.effects.SmeltingPct
	if a.broken {
		interval := max(0, min(now, a.until)-a.last)
		a.brokenTime += interval
		if a.sundered {
			a.sunderedTime += interval
		}
	}
	a.last = now
	if a.until > 0 && now+1e-9 >= a.until {
		a.expired++
		at := a.until
		a.restore()
		a.record(at)
	}
}

// Возвращаем признак перехода в полное разрушение. Обновление времени
// не выдаёт новый заряд и не меняет момент первого разрушения.
func (a *armourEvents) apply(now, amount, duration float64) bool {
	if a.sundered || amount <= 0 || a.base <= 0 || duration <= 0 {
		return false
	}
	floor := 0.
	if a.overbreak {
		floor = -a.base
	}
	a.left = max(floor, a.left-amount)
	a.until = now + duration
	if a.broken || a.left > 1e-9 {
		return false
	}
	a.left, a.broken = min(0, a.left), true
	if a.breaks == 0 {
		a.first = now
	}
	a.breaks++
	return true
}

func (a *armourEvents) report(s map[string]float64, seconds float64) {
	a.advance(seconds)
	a.reportBreakSupport(s)
	if a.smeltingSeconds > 0 && seconds > 0 {
		s["SmeltingMeanTakenPct"] = a.smeltingSeconds / seconds
	}
	s["FinalEnemyArmour"] = a.left
	s["ArmourBreakCount"] = a.breaks
	if a.breaks > 0 {
		s["FirstArmourBreakSeconds"] = a.first
	}
	s["ArmourBreakUptimePct"] = 100 * a.brokenTime / seconds
	s["SunderedUptimePct"] = 100 * a.sunderedTime / seconds
	s["SunderCount"] = a.sunders
	s["ArmourBreakConsumed"] = a.consumed
	s["ArmourBreakExpired"] = a.expired
}

type armourStrike struct {
	breakSupport
	bonusParts                                                                  native.HitParts
	consumeStun                                                                 float64
	implode                                                                     bool
	parts                                                                       native.HitParts
	alternate                                                                   native.SkillDamage
	flat, fromHit, fromPhysical, fromFire, fromChaos, duration, consume, charge float64
	sunder                                                                      bool
	landed, earned                                                              remainder
	hits, bonus, seconds                                                        float64
}

func breakMultiplier(kind string) float64 {
	rules := clientmeta.Hazards()
	switch kind {
	case "normal":
		return rules.NormalBreakMultiplier
	case "magic":
		return rules.MagicBreakMultiplier
	default:
		return 1
	}
}

func usesArmourBreak(m build.Model) bool {
	// Узел Anvil’s Weight превращает в источник разрушения любое попадание.
	const anvilWeight = 58704
	if slices.Contains(m.Nodes, anvilWeight) {
		nodes, _ := activeNodes(m)
		if slices.Contains(nodes, anvilWeight) {
			return true
		}
	}
	for i, g := range m.Groups {
		if included(g, i+1 == m.MainGroup) && (g.Gems[0].ID == "Metadata/Items/Gems/SkillGemArmourBreaker" || g.Gems[0].ID == "Metadata/Items/Gem/SkillGemArmourPiercingRounds") {
			return true
		}
	}
	return false
}

func (g *damageGroup) breakRule(mult float64) bool {
	b := &g.armour
	b.duration = g.damage.Mods.Resolve("ArmourBreakDuration", nil).Apply(clientmeta.Hazards().ArmourBreakSeconds, modifier.Exact)
	if g.bonus("BreakCry") > 0 {
		return true
	}
	if g.bonus("ImplodeArmour") > 0 {
		b.implode = true
		return true
	}
	b.sunder = g.series != nil && g.series.id == "SunderPlayer" || g.bonus("SunderOnHit") > 0
	b.consume = g.bonus("ConsumeBreak")
	if g.series != nil && g.series.id == "LeapSlamPlayer" {
		b.consumeStun = g.series.part.Value(g.series.level, "active_skill_consume_enemy_fully_broken_armour_to_gain_hit_damage_stun_multiplier_+%")
		b.consume += g.damage.Stats["QualityAgainstBroken"]
	}
	if b.sunder || b.consume > 0 || g.shot != nil && g.shot.id == "HighVelocityRoundsPlayer" {
		return true
	}
	normal := g.damage.Mods.Resolve("ArmourBreak", nil).Apply(1, modifier.Exact)
	critical := g.damage.Mods.Resolve("ArmourBreak", modifier.Scope{"critical": true}).Apply(1, modifier.Exact)
	mult *= normal + (critical-normal)*g.damage.Stats["CritChance"]/100
	b.flat = mult * (g.damage.Stats["BaseArmourBreak"] + g.bonus("PinBreak") + g.damage.Stats["AppliedParryBreak"])
	b.fromPhysical = mult * g.bonus("ParriedBreak") / 100
	b.fromFire = mult * g.bonus("BreakFromFire") / 100
	b.fromChaos = mult * g.bonus("ChaosBreak") / 100
	b.fromHit = mult * g.bonus("ArmourBreakFromHit") / 100
	b.charge = g.bonus("ArmourBreakCharge") / 100
	return g.prepareBreakSupport(mult) || b.consumeStun > 0 || g.bonus("StunBreak") > 0 || b.fromChaos > 0 || b.flat > 0 || b.fromHit > 0 || b.fromPhysical > 0 || b.fromFire > 0
}

func (p *rotationPlan) prepareBreak(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, t native.Target) error {
	mult := breakMultiplier(opponentKind(m.Config["enemyProfile"].Value))
	remaining := configured(m, "enemyArmourBreakRemaining", 0)
	active := remaining > 0
	for _, g := range p.groups {
		if g.damage.Stats["BeetleLimit"] > 0 && g.rate > 0 {
			active = true
		}
		if !g.minion && g.breakRule(mult) {
			active = true
			if g.index == m.MainGroup && g.armour.flat > 0 {
				r.Stats["ArmourBreakPerHit"] = g.armour.flat
			}
		}
	}
	if !active {
		return nil
	}
	s := r.Stats
	duration := r.Modifiers.Resolve("ArmourBreakDuration", nil).Apply(clientmeta.Hazards().ArmourBreakSeconds, modifier.Exact)
	s["ArmourBreakSeconds"] = duration
	a := &armourEvents{overbreak: r.Modifiers.Resolve("NegativeArmour", nil).Known, left: s["EnemyArmour"], base: s["EnemyArmour"] + s["EnemyArmourLost"], broken: t.BrokenArmour, sundered: t.SunderedArmour}
	if a.broken || a.left < a.base {
		a.until = configured(m, "enemyArmourBreakRemaining", duration)
	}
	p.fight.armour = a
	assumption(r, "target.armourEvents", "В ротации учитывается броня перед каждым ударом. Шанс попадания накапливается до целого успеха. Для частичного разрушения принято то же время, что для полного, с обновлением при новом разрушении. DPS отдельного умения показан для начала боя.")
	p.breakAssumptions(r)
	return p.prepareArmourVariants(ctx, c, m, r, t.BrokenArmour)
}

// Условные свойства дерева вычисляем один раз для каждого состояния,
// не меняя ни модель пользователя, ни исходные показатели группы.
func (p *rotationPlan) prepareArmourVariants(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, broken bool) error {
	m.Config = maps.Clone(m.Config)
	setFlag(&m, "enemyBrokenArmour", !broken)
	setFlag(&m, "enemySunderedArmour", false)
	for _, g := range p.groups {
		if g.minion {
			if !p.fight.armour.trackMinions {
				assumption(r, "rotation.minionArmour", "Удары зомби и команды учитывают броню в момент попадания. Обычные атаки постоянных приспешников усреднены по времени действия каждого состояния брони.")
			}
			p.fight.armour.trackMinions = true
			g.minions = p.fight.armour
			g.minionSeconds = p.fight.seconds
			continue
		}
		other, err := c.secondary(ctx, m, g.index)
		if err != nil {
			return err
		}
		g.armour.alternate = g.damage
		g.armour.alternate.Stats = other.Stats
		g.armour.alternate.Mods = other.Modifiers
	}
	return nil
}

func (f *fight) againstArmour(g *damageGroup) native.SkillDamage {
	d := g.damage
	a := f.armour
	if a == nil {
		return d
	}
	a.advance(f.now)
	if !a.broken {
		f.bolts.riven = 0
	}
	if a.broken != d.Target.BrokenArmour && g.armour.alternate.Stats != nil {
		d = g.armour.alternate
	}
	d.Target.Armour, d.Target.BrokenArmour, d.Target.SunderedArmour = a.left, a.broken, a.sundered
	d.Target.BreakEffects = a.effects
	return d
}

func (b *armourStrike) empower(d native.SkillDamage) native.SkillDamage {
	if d.Target.BrokenArmour && b.consume > 0 {
		return d.Scaled(1 + b.consume/100)
	}
	return d
}

func (b *armourStrike) record(d native.SkillDamage, seconds float64) {
	part := d.Calculate(1, nil)
	b.hits += part.Hits
	b.parts.AddScaled(part.Parts, 1)
	b.bonus += part.BreakBonus

	b.seconds = seconds
}

func (f *fight) breakAmount(b *armourStrike, d native.SkillDamage, n float64) float64 {
	physical := d.PhysicalHits(1) / max(1e-9, d.ExpectedHits())
	base := b.flat + b.fromFire*d.FireOnHit() + b.fromChaos*d.ChaosOnHit() + b.fromHit*d.DamageOnHit() + b.fromPhysical*physical
	return n * (base + f.supportBreak(b, d, n, physical)) * f.frost.mark.breakFactor(f.now)
}

func (f *fight) hitArmour(g *damageGroup, d native.SkillDamage, weight float64) {
	b, a := &g.armour, f.armour
	if d.Target.BrokenArmour || d.Target.BreakEffects.SmeltingPct > 0 {
		parts := d.BreakParts()
		b.bonusParts.AddScaled(parts, d.ExpectedHits()*weight)
	}
	if g.link == nil {
		b.record(d, f.seconds)
	}
	n := b.landed.take(d.ExpectedHits() * weight)
	if n <= 0 || d.Stats["AverageDamage"] <= 0 {
		return
	}
	switch {
	case b.implode && a.broken:
		f.implodeArmour(g)
	case b.sunder && a.broken:
		a.sundered = true
		a.sunders++
		a.until = f.now + b.duration
	case (b.consume > 0 || b.consumeStun > 0) && a.broken:
		a.consumed++
		f.scavengeShards()
		a.restore()
	default:
		f.applyBreak(g, f.breakAmount(b, d, n))
	}
	a.record(f.now)
}

func (f *fight) implodeArmour(g *damageGroup) {
	if !f.runicBreak(g) {
		return
	}
	f.armour.consumed++
	f.scavengeShards()
	f.armour.restore()
	f.childArmour(g, onArmourConsumed)
}
