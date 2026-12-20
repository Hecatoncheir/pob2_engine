package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	forgeAction   = "RedbladeForgePlayer"
	seaAction     = "BrinerotConduitPlayer"
	snowAction    = "MutewindTempestPlayer"
	chariotAction = "MountedChargePlayer"
)

func (c *Calculator) weaponObject(m build.Model, r *calculation.Result, g build.Gem, source string) bool {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 {
		return false
	}
	a := chains[0].Root
	switch a.ID {
	case forgeAction, seaAction, snowAction, chariotAction:
	default:
		return false
	}
	if q, ok := sequenceOf(g); ok {
		q.describe(r)
	}
	main, off := c.held(m, "Weapon 1"), c.held(m, "Weapon 2")
	hand := 1
	if a.ID != chariotAction && m.Config["throwOffHand"].Value == "true" && !martialWeapon(off) {
		missing(r, "throwOffHand", "Для броска левой рукой выберите воинское оружие во второй руке.")
		return true
	}
	if !martialWeapon(main) || (a.ID != chariotAction && m.Config["throwOffHand"].Value == "true") {
		hand = 2
		main, off = off, main
	}
	if !martialWeapon(main) || main.weapon.Speed <= 0 {
		if a.ID != seaAction {
			diagnostic(r, "missing", source, "Для расчёта удара требуется воинское оружие в активном наборе.")
		}
		return true
	}
	s := r.Stats
	s["WeaponPhysicalMin"], s["WeaponPhysicalMax"] = main.weapon.Min, main.weapon.Max
	s["WeaponSpeed"] = main.weapon.Speed
	addCritical(r, main.weapon.Crit, source)
	s["RiteLevel"] = float64(g.Level)
	s["WeaponObject"] = 1
	if a.ID == chariotAction {
		mountedRide(m, r, a, g, source)
		return true
	}
	s["ObjectHand"] = float64(hand)
	s["ObjectDual"] = 0
	if martialWeapon(off) {
		s["ObjectDual"] = 1
		s["ObjectSecondMin"], s["ObjectSecondMax"] = off.weapon.Min, off.weapon.Max
		s["ObjectCritDelta"] = off.weapon.Crit - main.weapon.Crit
	}
	p := a.Parts[0]
	s["ObjectDuration"] = r.Modifiers.Resolve("Duration", nil).Apply((p.Value(g.Level, "base_skill_effect_duration")+r.Modifiers.Resolve("DurationMs", nil).Base)/1000, modifier.Exact)
	objectConditions(m, r, p, g, source)
	if a.ID == snowAction {
		s["MutewindCopyDistance"] = configured(m, "mutewindCopyDistance", 0)
	}
	s["ObjectStrikes"] = configured(m, "objectStrikeRate", 0)
	s["ObjectSlams"] = configured(m, "slamEventRate", 0)
	s["ObjectMissiles"] = configured(m, "objectProjectileRate", 0)
	s["ObjectFlight"] = configured(m, "projectileFlightSeconds", 0)
	key := "redblade_forge_maximum_durability"
	s["ForgeDurability"] = math.Floor(p.Value(g.Level, key) + a.QualityBonus(g.Quality, key))
	t := a.Timing(g.Level)
	r.Modifiers.Add("Seconds", modifier.Base, 1/main.weapon.Speed+t.Added, source)
	r.Modifiers.Add("Speed.attack", modifier.More, t.Speed, source)
	addCastTime(r, g.ID, source)
	assumption(r, source+".contact", "Частоты внешних ударов и пролётов через объект задаются в условиях. Цель в зоне действия, очередной контакт происходит через один интервал. Брошенное оружие повторно размещается после исчерпания прочности или срока и восстановления умения.")
	return true
}

type objectPayload struct {
	attacks map[string]*childAttack
	actions map[string]clientmeta.Action
}

func (g *damageGroup) preparePayload() {
	if g.damage.Stats["WeaponObject"] == 0 {
		return
	}
	chain := clientmeta.Actions(g.id)[0]
	payload := &objectPayload{attacks: map[string]*childAttack{}, actions: map[string]clientmeta.Action{}}
	g.payload = payload
	for _, a := range chain.Linked {
		payload.actions[a.ID] = a
		if len(a.Parts) == 0 || a.Parts[0].Damage[g.rite.level] <= 0 {
			continue
		}
		d := thrownDamage(g.damage, a, g.rite.level)
		hit := &damageGroup{index: g.index, id: a.ID, damage: d, automatic: true, grantedAttack: true}
		child := &childAttack{hit: hit}
		g.children = append(g.children, child)
		payload.attacks[a.ID] = child
	}
	if chain.Root.ID == chariotAction {
		for _, p := range chain.Root.Parts[:2] {
			var extra modifier.List
			if n := p.Value(g.rite.level, "active_skill_hit_damage_stun_multiplier_+%_final"); n != 0 {
				extra.Add("StunBuildup", modifier.More, n, p.ID)
			}
			payload.attacks[p.ID] = g.childPart(p, g.rite.level, extra)
		}
	}
}

func (g *damageGroup) launchPayload(f *fight, id string, at float64) {
	g.launchPayloadAt(f, id, at, g.damage.Stats["ObjectTargetDistance"])
}

func (g *damageGroup) launchPayloadAt(f *fight, id string, at, distance float64) {
	v := g.payload.attacks[id]
	if v == nil || at > f.seconds+timeEpsilon {
		return
	}
	factor := 1.0
	if a := g.payload.actions[id]; len(a.Parts) > 0 && g.damage.Stats["ObjectDual"] > 0 {
		factor += a.Parts[0].Value(g.rite.level, "active_skill_damage_+%_final_while_dual_wielding") / 100
	}
	v.casts++
	if !g.objectInRange(id, distance) {
		f.gems.add("ThrownOutsideArea", 1)
		return
	}
	if at <= f.now+timeEpsilon {
		f.extraStrike(v.hit, factor)
		return
	}
	f.queueAttack(scheduledAttack{at: at, hit: v.hit, factor: factor})
}

// Периоды привязаны к размещению. При совпадении сначала обрабатываем
// сотрясение, затем точечный удар или снаряд, если осталась прочность.
type objectClock struct{ period, next float64 }

func newObjectClock(rate float64) objectClock {
	if rate <= 0 {
		return objectClock{next: math.Inf(1)}
	}
	return objectClock{period: 1 / rate, next: 1 / rate}
}
func (c *objectClock) advance() { c.next += c.period }

func (g *damageGroup) useObject(f *fight) {
	s := g.damage.Stats
	var end float64
	switch g.rite.id {
	case forgeAction:
		end = g.useForge(f)
	case seaAction:
		end = g.useConduit(f)
	case snowAction:
		end = g.useTempest(f)
	}
	f.finishPlacement(g, min(end, s["ObjectDuration"]))
}

func (g *damageGroup) useForge(f *fight) float64 {
	s := g.damage.Stats
	interval := g.rite.value("redblade_forge_stack_interval_ms") / 1000
	if interval <= 0 {
		return s["ObjectDuration"]
	}
	const eruption = "RedbladeForgeEruptionPlayer"
	strike, slam := newObjectClock(s["ObjectStrikes"]), newObjectClock(s["ObjectSlams"])
	ready, spent := 0.0, 0
	for n := int(s["ForgeDurability"]); n > 0; {
		at := min(strike.next, slam.next)
		if at >= s["ObjectDuration"] || f.now+at > f.seconds {
			return s["ObjectDuration"]
		}
		if at == slam.next {
			slam.advance()
			if at+timeEpsilon < ready {
				continue
			}
			ready = at + float64(g.payload.actions[eruption].Cooldown[g.rite.level][1])/1000
			g.launchPayload(f, eruption, f.now+at)
		} else {
			strike.advance()
			if int(math.Floor((at+timeEpsilon)/interval)) <= spent {
				continue
			}
			spent++
			g.launchPayload(f, "RedbladeForgeFlarePlayer", f.now+at)
		}
		n--
		f.gems.add("ForgeDurabilityUsed", 1)
		if n == 0 {
			return at
		}
	}
	return s["ObjectDuration"]
}

func (g *damageGroup) useTempest(f *fight) float64 {
	s := g.damage.Stats
	shot, slam := newObjectClock(s["ObjectMissiles"]), newObjectClock(s["ObjectSlams"])
	n := s["MutewindDurability"]
	for n > 0 {
		at := min(shot.next, slam.next)
		if at >= s["ObjectDuration"] || f.now+at > f.seconds {
			return s["ObjectDuration"]
		}
		cost, delay := 1.0, s["ObjectFlight"]
		isSlam := at == slam.next
		if isSlam {
			slam.advance()
			cost, delay = s["MutewindSlamHitCost"], s["MutewindSlamDelaySeconds"]
		} else {
			shot.advance()
		}
		if cost <= 0 || n < cost {
			continue
		}
		n -= cost
		f.gems.add("MutewindDurabilityUsed", cost)
		if isSlam {
			g.launchPayload(f, "MutewindTempestSnowballPlayer", f.now+at+delay)
		} else {
			g.tempestMissile(f, f.now+at+delay)
		}
		if n == 0 {
			return at
		}
	}
	return s["ObjectDuration"]
}

func (g *damageGroup) useConduit(f *fight) float64 {
	s := g.damage.Stats
	shot, strike := newObjectClock(s["ObjectMissiles"]), newObjectClock(s["ObjectStrikes"])
	const arc = "BrinerotArcingLightningPlayer"
	const living = "BrinerotLivingLightningPlayer"
	arcReady, boltReady := 0.0, 0.0
	level := g.rite.level
	for n := int(s["BrinerotDurability"]); n > 0; {
		at := min(shot.next, strike.next)
		if at >= s["ObjectDuration"] || f.now+at > f.seconds {
			return s["ObjectDuration"]
		}
		if at == strike.next {
			strike.advance()
			if at+timeEpsilon < boltReady {
				continue
			}
			boltReady = at + float64(g.payload.actions[living].Cooldown[level][1])/1000
			g.lightningBolts(f, at, g.payload.actions[living].Parts[0])
		} else {
			shot.advance()
			if at+timeEpsilon < arcReady {
				continue
			}
			arcReady = at + float64(g.payload.actions[arc].Cooldown[level][1])/1000
			g.launchPayload(f, arc, f.now+at)
		}
		f.gems.add("BrinerotDurabilityUsed", 1)
		n--
		if n == 0 {
			return at
		}
	}
	return s["ObjectDuration"]
}
func (g *damageGroup) lightningBolts(f *fight, at float64, p clientmeta.Part) {
	const zap = "BrinerotLivingLightningZapPlayer"
	a := g.payload.actions[zap]
	level := g.rite.level
	cast := a.Parts[0].Value(level, "living_lightning_beam_attack_time_ms") / 1000
	period := max(cast, float64(a.Cooldown[level][1])/1000)
	for i := range int(p.Value(level, "living_lightning_maximum_number_of_attacks")) {
		delay := cast + float64(i)*period
		if delay <= p.Value(level, "base_skill_effect_duration")/1000 {
			g.launchPayload(f, zap, f.now+at+delay)
		}
	}
}
