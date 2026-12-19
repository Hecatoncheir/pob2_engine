package engine

import (
	"maps"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const quarterstaffParry = "ParryQuarterstaffPlayer"

func activeGuard(id string) bool {
	switch id {
	case "ParryPlayer", "ShieldBlockPlayer", "ParrySwordPlayer", "ParryDaggerPlayer", "ParrySwordTwoHandPlayer", quarterstaffParry, "RedirectionPlayer":
		return true
	}
	return false
}

func redirection(id string) bool {
	return strings.HasSuffix(id, "/SkillGemRedirection")
}

func guardShield(a clientmeta.Action, level int, off equipment) (weaponStats, bool) {
	if off.unverified || !strings.Contains(off.definition.ID, "/Shields/") {
		return weaponStats{}, false
	}
	armour := off.mods.Resolve("Armour", nil).Base
	evade := off.mods.Resolve("Evasion", nil).Base
	suffix := "_damage_per_5_shield_armour"
	if a.ID == "ParryPlayer" {
		if evade <= 0 {
			return weaponStats{}, false
		}
		armour += evade
		suffix += "_and_evasion_rating"
	} else if evade > 0 {
		return weaponStats{}, false
	}
	p := a.Parts[0]
	steps := math.Floor(armour / 5)
	w := weaponStats{Min: steps * p.Value(level, "off_hand_minimum_added_physical"+suffix), Max: steps * p.Value(level, "off_hand_maximum_added_physical"+suffix), Crit: p.ShieldCrit(level)}
	return w, w.Max > 0
}

func guardSource(a clientmeta.Action, level int, main, off equipment) (weaponStats, bool) {
	switch a.ID {
	case "RedirectionPlayer", quarterstaffParry:
		if main.matchesWeapon("staff") {
			return *main.weapon, true
		}
	case "ParrySwordTwoHandPlayer":
		if main.matchesWeapon("sword") && strings.Contains(main.definition.ID, "/TwoHandSwords/") {
			return *main.weapon, true
		}
	case "ParryDaggerPlayer", "ParrySwordPlayer":
		return guardOffHand(a.ID, main, off)
	default:
		if !strings.Contains(main.definition.ID, "/TwoHandWeapons/") {
			return guardShield(a, level, off)
		}
	}
	return weaponStats{}, false
}

func guardOffHand(id string, main, off equipment) (weaponStats, bool) {
	kind := "sword"
	if id == "ParryDaggerPlayer" {
		kind = "dagger"
	}
	if !off.matchesWeapon(kind) || main.weapon == nil || main.unverified || strings.Contains(main.definition.ID, "/TwoHandWeapons/") {
		return weaponStats{}, false
	}
	return *off.weapon, true
}

func (c *Calculator) guardWeapon(m build.Model, r *calculation.Result, gem build.Gem, a clientmeta.Action, source string) bool {
	w, ok := guardSource(a, gem.Level, c.held(m, "Weapon 1"), c.held(m, "Weapon 2"))
	if !ok {
		if a.ID == quarterstaffParry {
			missing(r, source, "Для парирования боевым посохом выберите боевой посох в активном комплекте.")
			return false
		}
		missing(r, source, "Для ответного удара нужен подходящий щит или оружие в указанной умением руке активного комплекта.")
		return false
	}
	s := r.Stats
	s["WeaponPhysicalMin"], s["WeaponPhysicalMax"] = w.Min, w.Max
	s["AttackDamagePct"] = a.Parts[0].Damage[gem.Level] / 100
	addCritical(r, w.Crit, source)
	if a.ID == quarterstaffParry {
		more := a.Parts[0].Value(gem.Level, "active_skill_hit_damage_stun_multiplier_+%_final")
		r.Modifiers.Add("StunBuildup", modifier.More, more, source)
		warn(r, source, "Рассчитано импортированное техническое парирование боевым посохом. Предмет или действие, выдающие эту версию в игре, пока не подтверждены.")
	}
	assumption(r, source, "Подготовка блока задаётся долей подходящих ударов. Ответ следует сразу после блока в пределах досягаемости. Накопление оглушения оценено по урону после защиты. Длительность оглушения задаётся в условиях боя.")
	return true
}

type activeGuardState struct {
	*grantedClock
	parry, projectile, disabled                        bool
	readiness, rangeM, distance, threshold, stunPeriod float64
	stunnedUntil, nextBlock, expires, bonus, duration  float64
	prepared                                           remainder
}

func playerGuardStunPeriod(m build.Model, r *calculation.Result, mods modifier.List) float64 {
	if m.Config["guardStunSeconds"].Value != "" {
		return configured(m, "guardStunSeconds", 0)
	}
	speed := mods.Resolve("StunRecovery", nil).Apply(1, modifier.Exact)
	if speed <= 0 {
		warn(r, "rotation.guard.stun", "Скорость восстановления после оглушения должна быть положительной.")
		return math.Inf(1)
	}
	return clientmeta.PlayerStunDuration() / speed
}

func (p *rotationPlan) addGuard(m build.Model, r *calculation.Result, v *grantedClock) {
	if p.fight.gems.guard != nil {
		warn(r, "guard", "Одновременно можно подготовить только один активный блок. Использовано первое умение.")
		return
	}
	h := &activeGuardState{grantedClock: v, parry: v.action.ID != "ShieldBlockPlayer", projectile: m.Config["guardProjectile"].Value == "true", disabled: m.Config["unblockable"].Value == "true"}
	h.distance = configured(m, "enemyDistance", 0)
	h.readiness = configured(m, "guardReadyPct", 100) / 100
	h.stunPeriod = playerGuardStunPeriod(m, r, v.hit.damage.Mods)
	if configured(m, "incomingInterval", 0) <= 0 {
		diagnostic(r, "info", "guard", "Ответы возникают только на входящие удары. Для серии укажите урон противника и интервал между ударами.")
	}
	if v.part.part.Has("always_light_stun") {
		v.hit.damage.Stats["AlwaysLightStun"] = 1
	}
	h.setupGuard(r.Stats)
	p.fight.gems.guard = h
	p.groups = append(p.groups, v.hit)
}

func (h *activeGuardState) setupGuard(s map[string]float64) {
	val := h.part.value
	h.rangeM = val("base_maximum_active_block_distance_for_non_projectiles") / 10
	if h.projectile {
		h.rangeM = val("base_maximum_active_block_distance_for_projectiles") / 10
	}
	if !h.parry {
		h.rangeM = val("melee_strike_bonus_attack_distance") / 10
	}
	h.threshold = s["StunThreshold"] * (1 + val("stun_threshold_+%_final_while_performing_action")/100)
	h.threshold = h.hit.damage.Mods.Resolve("HeavyStunThresholdAction", nil).Apply(h.threshold, modifier.Exact)
	s["GuardStunThreshold"] = h.threshold
	s["GuardRangeMetres"] = h.rangeM
	s["GuardHitAverage"] = h.hit.damage.Stats["AverageDamage"]
	if !h.parry || h.hit.bonus("CannotParry") > 0 {
		return
	}
	mods := h.hit.damage.Mods
	h.duration = mods.Resolve("ParryDuration", nil).Apply(2, modifier.Exact)
	mag := mods.Resolve("ParryMagnitude", nil)
	mag.Increased += val("parried_magnitude_+%")
	h.bonus = mag.Apply(.5, modifier.Exact)
	h.hit.damage.Stats["AppliedParryBreak"] = h.hit.bonus("ParryBreak")
	s["ParriedDamageTakenMorePct"] = 100 * h.bonus
	s["ParriedDuration"] = h.duration
}

func (f *fight) guardHit(d *sharedDefence) bool {
	h := f.gems.guard
	if h == nil || h.disabled || f.now+timeEpsilon < max(h.stunnedUntil, h.nextBlock) {
		return false
	}
	if h.parry && h.distance > h.rangeM {
		return false
	}
	if h.prepared.take(h.readiness) == 0 {
		return false
	}
	s := d.stats
	s["ActiveBlocks"]++
	f.mountainBlock(h.hit)
	if h.stunWithBanner(s, f.now, f.mounted) || h.distance > h.rangeM {
		return true
	}
	h.nextBlock = f.now + max(h.part.value("base_minimum_channel_time_ms")/1000, h.action.Timing(h.part.level).Base)
	h.hit.uses++
	f.extraStrike(h.hit, 1)
	s["GuardRetaliations"]++
	if h.parry {
		f.applyParry(h, s)
	}
	return true
}

func (h *activeGuardState) heavyStun(s map[string]float64, now float64) bool {
	return h.stunWithBanner(s, now, mountedAura{})
}

func (h *activeGuardState) stunWithBanner(s map[string]float64, now float64, aura mountedAura) bool {
	if h.threshold <= 0 {
		return false
	}
	impact := max(0, s["EstimatedHitTaken"]-s["EstimatedColdHitTaken"]) + s["EstimatedPhysicalHitTaken"]
	if !h.projectile {
		impact *= 1.33
	}
	s["GuardStunBuildupPct"] += impact * (100 - s["EvadeChance"]) / (h.threshold * aura.thresholdFactor(now))
	if s["GuardStunBuildupPct"] < 100 {
		return false
	}
	s["GuardStunBuildupPct"] = 0
	s["GuardHeavyStuns"]++
	h.stunnedUntil = now + h.stunPeriod
	return true
}

func (f *fight) applyParry(h *activeGuardState, s map[string]float64) {
	s["Parries"]++
	f.parry.melee, f.parry.projectile = !h.projectile, h.projectile
	if h.part.value("global_chance_to_blind_on_hit_%") == 100 {
		f.gains.blind.start(f.now, f.seconds, 4000, 20)
	}
	if h.duration <= 0 {
		return
	}
	h.expires = f.now + h.duration
	f.parriedChance = 1
}

func (f *fight) parriedAttack(g *damageGroup, factor, bleedChance, bleedMore float64) bool {
	h := f.gems.guard
	if h == nil || h.expires <= 0 {
		return false
	}
	if h.expires <= f.now+timeEpsilon {
		f.parriedChance = 0
		h.expires = 0
		return false
	}
	if f.parriedChance <= 0 || g.minion || (!g.grantedAttack && !clientmeta.HasTag(g.id, "Attack")) {
		return false
	}
	original, alternate := g.damage, g.armour.alternate
	g.damage = parriedHit(original, f.parriedChance)
	g.armour.alternate = parriedHit(alternate, f.parriedChance)
	g.support.extraHits += (g.damage.Stats["HitChance"] - original.Stats["HitChance"]) * max(1, g.damage.Target.HitsPerUse) / 100
	f.applyStrike(g, factor*(1+h.bonus*f.parriedChance), bleedChance, bleedMore)
	g.damage, g.armour.alternate = original, alternate
	return true
}

func parriedHit(d native.SkillDamage, chance float64) native.SkillDamage {
	if d.Stats != nil && d.Stats["HitChance"] < 100 {
		d.Stats = maps.Clone(d.Stats)
		d.Stats["HitChance"] += (100 - d.Stats["HitChance"]) * chance
	}
	return d
}
