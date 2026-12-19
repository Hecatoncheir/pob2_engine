package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const kineticOverloadAction = "KineticOverloadPlayer"

// Стоимости Mana и ManaPerMinute равны нулю в строках всех 40 уровней
// GrantedEffectsPerLevel снимка 27491293; Timing опускает нулевые строки.
func prepareKineticOverload(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	s := r.Stats
	s["KineticOverload"] = 1
	s["KineticHalfAngle"] = p.Value(g.Level, "hazardous_holdout_cone_angle") / 2
	s["KineticDecayDelaySeconds"] = p.Value(g.Level, "active_skill_heavy_stun_decay_after_action_delay_ms") / 1000
	s["RaisedShield"] = 1
	s["KineticHoldSeconds"] = max(p.Value(g.Level, "base_minimum_channel_time_ms")/1000, configured(m, "supportChannelSeconds", 0))
	s["KineticEndSeconds"] = p.Value(g.Level, "channel_skill_end_animation_duration_override_ms") / 1000
	s["KineticWindowSeconds"] = p.Value(g.Level, "raise_shield_base_retaliation_duration_ms") / 1000
	s["KineticMorePerFive"] = p.Value(g.Level, "damage_+%_final_per_5%_heavy_stun_threshold_buildup")
	s["BaseManaCost"] = a.Timing(g.Level).Cost["Mana"]
	s["ManaCost"] = s["BaseManaCost"]
	if p.Has("global_always_hit") {
		r.Modifiers.Add("AlwaysHit", modifier.Base, 1, source)
	}
	r.Modifiers.Add("StunBuildup", modifier.More, p.Value(g.Level, "active_skill_hit_damage_stun_multiplier_+%_final"), source)
	if p.Has("always_light_stun") {
		s["AlwaysLightStun"] = 1
	}
	assumption(r, source, "После удержания возможна одна волна. При попадании по восприимчивой цели учитывается лёгкое оглушение, если не наступило тяжёлое. Без порога тяжёлого оглушения учитывается только лёгкое.")
}

type kineticOverload struct {
	angle, halfAngle, delay, decay   float64
	guard                            activeGuardState
	blocked, interrupted             bool
	lastBlock, buildup, window, more float64
	end                              float64
	distance, reach                  float64
}

func (g *damageGroup) prepareKineticOverload(m build.Model, r *calculation.Result) {
	s := g.damage.Stats
	if s["KineticOverload"] == 0 {
		return
	}
	threshold := g.damage.Mods.Resolve("HeavyStunThresholdAction", nil).Apply(s["StunThreshold"], modifier.Exact)
	g.kinetic = &kineticOverload{
		angle: configured(m, "kineticTargetAngle", 0), halfAngle: s["KineticHalfAngle"],
		delay: s["KineticDecayDelaySeconds"], decay: 50,
		guard:  activeGuardState{threshold: threshold, stunPeriod: playerGuardStunPeriod(m, r, g.damage.Mods), projectile: m.Config["guardProjectile"].Value == "true"},
		window: s["KineticWindowSeconds"], more: s["KineticMorePerFive"],
		distance: configured(m, "enemyDistance", 0), reach: s["SecondaryRadius"] / 10,
	}
	assumption(r, "rotation.kinetic.range", "Цель считается точкой с заданным расстоянием и углом. Между удержаниями оглушение спадает после задержки на 50% полного порога за секунду.")
	if g.kinetic.guard.threshold <= 0 {
		warn(r, "rotation.kinetic", "Нет порога тяжёлого оглушения персонажа; урон волны не рассчитан.")
	}
	if g.kinetic.reach <= 0 {
		warn(r, "rotation.kinetic.range", "Не найдена дальность конуса; попадание волны не рассчитано.")
	}
}

func (k *kineticOverload) begin() {
	k.blocked, k.interrupted = false, false
}

func (k *kineticOverload) block(now float64, s map[string]float64) {
	k.blockWithBanner(now, s, mountedAura{})
}

func (k *kineticOverload) blockWithBanner(now float64, s map[string]float64, aura mountedAura) {
	k.blocked, k.lastBlock = true, now
	k.interrupted = k.guard.stunWithBanner(s, now, aura)
	k.buildup = s["GuardStunBuildupPct"]
	s["KineticBlocks"]++
}

func (f *fight) kineticInterrupted() bool {
	g := f.gems.guardEffects.channel
	return g != nil && g.kinetic != nil && g.kinetic.interrupted
}

func (f *fight) finishKineticInterruption(g *damageGroup) {
	f.gems.guardEffects.channel = nil
	f.gems.guardEffects.channelEnd = f.now
	f.gems.stats["KineticInterruptions"]++
	f.charges.upkeep.timeSaved += max(0, g.kinetic.end-f.now)
	f.until(min(f.seconds, g.kinetic.guard.stunnedUntil))
}

func (f *fight) kineticFactor(g *damageGroup) (float64, bool) {
	k := g.kinetic
	release := f.now - g.damage.Stats["KineticEndSeconds"]
	if !k.blocked || k.interrupted || k.guard.threshold <= 0 || release-k.lastBlock > k.window+timeEpsilon {
		return 0, false
	}
	more := math.Floor(k.buildup/5) * k.more
	k.blocked = false
	f.gems.stats["KineticBlasts"]++
	f.gems.stats["KineticLastDamageMorePct"] = more
	if k.reach <= 0 {
		return 0, false
	}
	if k.distance > k.reach+timeEpsilon || k.angle > k.halfAngle+timeEpsilon {
		f.gems.stats["KineticOutOfRange"]++
		return 0, false
	}
	return 1 + more/100, true
}

// Character.ot задаёт скорость в процентах в секунду. Здесь это доля
// полного порога. Применяется только между завершёнными удержаниями.
func (k *kineticOverload) rest(now float64, s map[string]float64) {
	if k.end <= 0 || now <= k.end+k.delay {
		return
	}
	loss := min(s["GuardStunBuildupPct"], (now-k.end-k.delay)*k.decay)
	s["GuardStunBuildupPct"] -= loss
	s["KineticDecayPct"] += loss
}
