package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const cycloneAction = "CyclonePlayer"
const arcticCyclone = "ArcticCyclonePlayer"

func isCyclone(action string) bool {
	return action == cycloneAction || action == arcticCyclone
}

func cycloneSword(e equipment) bool {
	return basicWeapon(e, "/OneHandSwords/") || basicWeapon(e, "/TwoHandSwords/")
}

func cycloneWeapon(m build.Model, r *calculation.Result, source string, g build.Gem, a clientmeta.Attack, main, off equipment) string {
	paired := a.Effect == cycloneAction && cycloneSword(main) && cycloneSword(off)
	if !paired && !(basicWeapon(main, "/TwoHandSwords/") && off.name == "") {
		reportAttackWeapon(r, source, a.Weapon, main, off)
		return ""
	}

	root := clientmeta.Actions(g.ID)[0].Root
	channelStats(m, r, g, root)
	s, p := r.Stats, root.Parts[0]
	w := *main.weapon
	s["WeaponPhysicalMin"], s["WeaponPhysicalMax"], s["WeaponSpeed"] = w.Min, w.Max, w.Speed
	if paired {
		prepareCycloneHands(r, p, source, w, *off.weapon)
	}
	s["CycloneEndTimePct"] = p.Stats["channel_end_duration_as_%_of_use_time"]
	s["CycloneStartLockTimePct"] = p.Stats["channel_start_lock_cancelling_of_attack_time_%"]
	s["CycloneSustainTimePct"] = p.Stats["main_channelling_action_sustains_every_%_of_attack_time"]
	s["CycloneMovementPenaltyPct"] = p.Stats["movement_speed_+%_final_while_performing_action"]
	s["CycloneQualityPenaltyPct"] = root.QualityBonus(g.Quality, "movement_speed_penalty_+%_while_performing_action")
	if gain := p.Value(g.Level, "active_skill_base_all_damage_%_to_gain_as_cold"); gain > 0 {
		s["CycloneBaseColdGainPct"] = gain
		r.Modifiers.Add("GainCold", modifier.Base, gain, source)
	}
	cycloneGround(m, r, p, source)
	attackHit(r, w, source, "weapon."+main.definition.ID, g, a)
	return "physical"
}

func cycloneGround(m build.Model, r *calculation.Result, p clientmeta.Part, source string) {
	name := selectedGroundElement(m, "cycloneGroundElement")
	if name == "" {
		return
	}
	pct := p.Stats["twister_gain_%_elemental_damage_of_corresponding_type"]
	r.Stats["CycloneGroundGainPct"] = pct
	r.Modifiers.Add("Gain"+name, modifier.Base, pct, source+".ground")
	assumption(r, source+".ground", "Выбранная стихия действует всё поддержание. Состояние цели от наземного эффекта задаётся отдельно в условиях боя.")
}

func selectedGroundElement(m build.Model, key string) string {
	element := configured(m, key, 0)
	if element != math.Trunc(element) || element < 1 || element > 3 {
		return ""
	}
	return [...]string{"Fire", "Cold", "Lightning"}[int(element)-1]
}

func prepareCycloneHands(r *calculation.Result, p clientmeta.Part, source string, main, off weaponStats) {
	recordOffHand(r.Stats, main, off)
	basicLocalDamage(r, false)
	r.Modifiers.Add("Seconds", modifier.Base, (1/off.Speed-1/main.Speed)/2, source+".dual")
	penalty := p.Stats["active_skill_attack_speed_+%_final_while_dual_wielding"]
	r.Modifiers.Add("Speed.attack", modifier.More, penalty, source+".dual")
	r.Stats["CycloneDualSpeedPct"] = penalty
	if p.Has("channel_end_ignores_dual_wielding_attack_speed_modifiers") {
		r.Stats["CycloneEndIgnoresDualSpeed"] = 1
	}
}

func finishCycloneRate(r *calculation.Result, rate float64) float64 {
	s := r.Stats
	if rate <= 0 {
		return rate
	}
	period := 1 / rate
	s["CycloneSpinSeconds"] = period
	s["CycloneStartLockSeconds"] = period * s["CycloneStartLockTimePct"] / 100
	s["CycloneSustainInterval"] = period * s["CycloneSustainTimePct"] / 100
	s["CycloneEndSeconds"] = period * s["CycloneEndTimePct"] / 100 * (1 + s["CycloneDualSpeedPct"]*s["CycloneEndIgnoresDualSpeed"]/100)
	speedCost := max(1e-9, s["ChannelSpeedFactor"])
	s["CycloneSpeedMultiplier"] = rate * s["AttackSeconds"] / speedCost
	s["ChannelManaPerSecond"] = s["ChannelBaseManaPerMinute"] / 60 * s["CycloneSpeedMultiplier"]
	s["BaseManaCost"] = s["ChannelManaPerSecond"] * period
	s["ManaCost"] = s["BaseManaCost"]
	finalSkillCosts(r)
	if r.Modifiers.Resolve("NoManaCost", nil).Known {
		s["ManaCost"] = 0
	}
	s["CycloneManaPerSecond"] = s["ManaCost"] * rate
	penalty := r.Modifiers.Resolve("MovingSkillPenalty", nil).Increased + s["CycloneQualityPenaltyPct"]
	support := r.Modifiers.Resolve("ActionPenalty", nil).Base
	s["MovementDuringActionPct"] = max(0, 100+s["CycloneMovementPenaltyPct"]*max(0, 1+penalty/100)*max(0, 1+support/100))
	return rate
}

type cycloneRotation struct {
	channelSeconds, endSeconds, lastSpin, from, until float64
	startLock, empowerSeconds, held, spins            float64
	active, ground, usedCoating, bloodCold            bool
	blood, sand                                       cycloneCoating
}

type cycloneCoating struct {
	period, next, until, damage float64
}

func (g *damageGroup) prepareCyclone(m build.Model, r *calculation.Result, a *attackSeries, parts []clientmeta.Part) {
	s := g.damage.Stats
	g.series, g.basic = a, &basicSeries{}
	a.blood = &native.BleedSeries{}
	if s["OffHandSpeed"] > 0 {
		g.basic.off = bladeHand(g.damage, true, false)
		assumption(r, "attack.cyclone.dual", "Цикл двух мечей использует среднее время обеих рук. Каждый меч наносит отдельное попадание со своим уроном и шансом критического удара.")
	}
	v := &cycloneRotation{channelSeconds: s["ChannelHeldSeconds"], endSeconds: s["CycloneEndSeconds"],
		startLock: s["CycloneStartLockSeconds"], empowerSeconds: a.part.Stats["cyclone_empower_duration_ms"] / 1000}
	g.cyclone = v
	v.setupCoating(m, r, parts, a, g)
	assumption(r, "attack.cyclone", "Цель остаётся в области Вихря. Удары начинаются после первого оборота. Если время поддержания задано, учтены начальная блокировка отмены и задержка после остановки. Расход маны и жизни начисляется за время поддержания с оплатой в начале оборота.")
}

func (v *cycloneRotation) setupCoating(m build.Model, r *calculation.Result, parts []clientmeta.Part, a *attackSeries, g *damageGroup) {
	v.ground = a.id == cycloneAction && m.Config["onCycloneBloodGround"].Value == "true"
	blood := v.ground || m.Config["onBloodStance"].Value == "true"
	sand := m.Config["onSandStance"].Value == "true"
	if !blood && !sand {
		return
	}
	if blood {
		p := parts[2]
		v.bloodCold = p.Has("cold_damage_can_inflict_bleeding")
		v.blood.period = p.Value(a.level, "cyclone_blood_coating_wave_frequency_ms") / 1000
		if p.Has("cyclone_blood_wave_scale_display_stat") {
			v.blood.period /= max(timeEpsilon, g.damage.Stats["CycloneSpeedMultiplier"])
		}
		v.blood.damage = p.Damage[a.level] / 100
		r.Stats["CycloneBloodWaveInterval"] = v.blood.period
	}
	if sand {
		p := parts[1]
		v.sand.period = a.part.Stats["cyclone_sand_coating_disk_frequency_ms"] / 1000
		v.sand.damage = p.Damage[a.level] / 100
		g.basic.wavePct = v.sand.damage
		g.basic.diskInterval = p.Value(a.level, "sand_disk_hit_frequency_ms") / 1000
		duration := g.damage.Mods.Resolve("SkillDuration", nil).Apply(p.Value(a.level, "base_skill_effect_duration")/1000, modifier.Exact)
		g.basic.diskSeconds = min(duration, configured(m, "sandDiskContactSeconds", duration))
		r.Stats["CycloneSandDiskInterval"] = v.sand.period
		r.Stats["CycloneSandDiskHitInterval"] = g.basic.diskInterval
		r.Stats["CycloneSandDiskDuration"] = duration
	}
	message := "Волны и диски попадают по основной цели. Обе заданные стойки усиливают первое поддержание. При включённой кровавой земле персонаж остаётся на ней."
	if a.id == arcticCyclone {
		message = "Волны и диски попадают по основной цели. Заданные стойки усиливают первое поддержание."
	}
	assumption(r, "attack.cyclone.coating", message)
}

func (f *fight) cycloneStep(g *damageGroup) {
	v := g.cyclone
	if !v.active || f.now > v.lastSpin+timeEpsilon {
		if !f.beginCyclone(g) {
			return
		}
	}
	cast := f.charges.skillTime(g, f.castTime(g))
	end := min(f.seconds, v.until, f.now+cast)
	if !f.payCyclone(g, (end-f.now)/cast) {
		v.active = false
		f.until(min(f.seconds, f.now+max(cast, v.endSeconds)))
		return
	}
	g.channelResolve(f.now, end-f.now)
	f.spinCyclone(g, end, cast)
	if f.now+timeEpsilon >= v.until {
		v.active = false
		f.until(min(f.seconds, f.now+v.endSeconds))
	}
}

func (f *fight) beginCyclone(g *damageGroup) bool {
	v := g.cyclone
	if !f.waitMana(g) {
		return false
	}
	v.active, v.from, v.until = true, f.now, f.seconds
	if v.channelSeconds > 0 {
		v.until = min(f.seconds, f.now+max(v.channelSeconds, v.startLock))
	}
	if !v.usedCoating {
		end := min(v.until, f.now+v.empowerSeconds)
		v.blood.start(f.now, end)
		v.sand.start(f.now, end)
	}
	if v.ground {
		v.blood.start(f.now, v.until)
	}
	return true
}

func (c *cycloneCoating) start(now, until float64) {
	c.next, c.until = now+c.period, until
}

func (c *cycloneCoating) due(end float64) float64 {
	if c.period <= 0 || c.next > min(c.until, end)+timeEpsilon {
		return math.Inf(1)
	}
	return c.next
}

func (f *fight) payCyclone(g *damageGroup, fraction float64) bool {
	v := g.cyclone
	started := f.now == v.from
	if started && fraction >= 1-timeEpsilon {
		if !f.startAction(g) {
			return false
		}
		g.uses++
		v.usedCoating = true
		return true
	}
	mana, life := f.manaPrice(g)*fraction, g.damage.Stats["LifeCost"]*fraction
	if f.mana.current+timeEpsilon < mana || f.life.current+timeEpsilon < life {
		f.missed++
		f.poolMisses++
		return false
	}
	if started {
		g.uses++
		v.usedCoating = true
	}
	f.overchannel.use(g, f.now)
	f.payMana(g, mana)
	f.life.spend(life)
	return true
}

func (f *fight) spinCyclone(g *damageGroup, end, cast float64) {
	v := g.cyclone
	start := f.now
	f.cycloneCoatings(g, end)
	f.until(end)
	v.lastSpin = f.now
	v.held += f.now - start
	if f.dead || end-start+timeEpsilon < cast {
		return
	}
	v.spins++
	f.basicHand(g, false, 1, false)
	if g.basic.off.Stats != nil {
		f.basicHand(g, true, 1, false)
	}
}

func (f *fight) cycloneCoatings(g *damageGroup, end float64) {
	v := g.cyclone
	for !f.dead {
		blood, sand := v.blood.due(end), v.sand.due(end)
		at := min(blood, sand)
		if math.IsInf(at, 1) {
			return
		}
		f.until(min(end, at))
		if f.dead {
			return
		}
		if blood <= sand {
			b := g.basic
			b.wavePct, b.blood = v.blood.damage, true
			f.waveHit(g, 1, false)
			b.wavePct, b.blood = v.sand.damage, false
			v.blood.next += v.blood.period
		} else {
			f.sandDisk(g, 1)
			v.sand.next += v.sand.period
		}
	}
}

func (v *cycloneRotation) report(s map[string]float64, prefix string, seconds float64) {
	if v == nil {
		return
	}
	s[prefix+"CycloneSpins"], s[prefix+"CycloneHeldSeconds"] = v.spins, v.held
	s[prefix+"CycloneUptimePct"] = 100 * v.held / math.Max(timeEpsilon, seconds)
}
