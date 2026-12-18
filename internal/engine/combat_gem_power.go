package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

var powerOps = map[string]supportOp{
	"refresh_ignite_duration_on_critical_strike_chance_%":                      flat("IgniteRefresh"),
	"ignite_effect_+%_final_against_frozen_enemies":                            flat("FrostfireBoost"),
	"support_frostfire_ignite_effect_+%_final_per_freeze_consumption":          flat("FrostfireExtra"),
	"consume_all_freeze_on_ignite":                                             preventFreeze,
	"gain_X_glory_when_an_enemy_is_killed":                                     flat("SupportKillGlory"),
	"support_stunforged_forged_in_flame_base_gain_cooldown_ms":                 flat("ForgeGainCooldownMS"),
	"support_stunforged_gain_X_forged_in_flame_on_striking_anvil_enemy":        flat("ForgeGain"),
	"support_stunforged_gain_X_forged_in_flame_on_striking_rare_anvil_enemy":   flat("ForgeRare"),
	"support_stunforged_gain_X_forged_in_flame_on_striking_unique_anvil_enemy": flat("ForgeUnique"),
	"instability_on_critical_%_chance":                                         flat("VolatileCrit"),
	"gain_X_volatility_on_empowered_skill_use":                                 flat("VolatileEmpower"),
	"gain_archon_elemental_when_you_ignite_enemy_chance_%":                     flat("IgniteArchon"),
	"gain_corrupted_blood_%_maximum_life_on_hit":                               flat("SelfBloodPct"),
	"your_strikes_are_vampirically_boosted":                                    flat("VampiricEveryStrike"),
}

// Счётчики попыток принадлежат конкретному умению. Нестабильность и
// Осквернённая кровь, напротив, общие для всех умений персонажа.
type powerSource struct {
	crit, hits, archon                    remainder
	onCrit, onEmpower, onIgnite, bloodPct float64
}

type combatPower struct {
	volatility
	selfBlood         float64
	empowered, immune bool
	mods              modifier.List
}

func (f *fight) preparePower(m build.Model, r *calculation.Result, g *damageGroup) {
	if g.minion {
		return
	}
	x := &g.support.power
	x.onCrit = g.bonus("VolatileCrit") / 100
	x.onEmpower = g.bonus("VolatileEmpower")
	x.onIgnite = g.bonus("IgniteArchon") / 100
	x.bloodPct = g.bonus("SelfBloodPct")
	p := &f.gems.powerEffects
	if x.bloodPct > 0 {
		p.immune = r.Modifiers.Resolve("CorruptedBloodImmune", nil).Known
	}
	if x.onIgnite > 0 {
		f.gems.track = true
		f.passive.effects.enableArchon(r.Modifiers, m.Config["archon"].Value == "true")
	}
	if x.onCrit+x.onEmpower <= 0 || p.enabled {
		return
	}
	p.enabled = true
	p.mods = r.Modifiers
	p.empowered = m.Config["empoweredAttack"].Value == "true"
	assumption(r, "support.volatility", "Вероятности критических ударов накапливаются до целого срабатывания. Взрыв нестабильности расходует щит, ману и здоровье. Отдельные эффекты получения удара от противника не срабатывают.")
}

func (f *fight) powerHit(g *damageGroup, hits float64) {
	x := &g.support.power
	if x.onCrit > 0 && x.crit.take(hits*g.damage.Stats["CritChance"]/100*x.onCrit) > 0 {
		f.addVolatility(1)
	}
	if x.bloodPct > 0 && !f.gems.powerEffects.immune {
		f.addSelfBlood(x.hits.take(hits) * x.bloodPct * f.gems.stats["Life"] / 100)
	}
}

func (f *fight) powerUse(g *damageGroup) {
	n := g.support.power.onEmpower
	if n > 0 && (f.gems.powerEffects.empowered || f.exerted(g)) {
		f.addVolatility(n)
	}
}

func (f *fight) exerted(g *damageGroup) bool {
	if g.bonus("VampiricEveryStrike") > 0 || g.support.ancestral {
		return true
	}
	if !clientmeta.HasTag(g.id, "Melee") {
		return false
	}
	for _, a := range f.chainState.active {
		if a.remaining > 0 && (a.kind == "infernal" || a.kind == "war") {
			return true
		}
	}
	return false
}

func (f *fight) addSelfBlood(n float64) {
	p := &f.gems.powerEffects
	gain := max(0, min(n, f.gems.stats["Life"]/2-p.selfBlood))
	p.selfBlood += gain
	f.gems.add("SelfCorruptedBloodApplied", gain)
}

func (f *fight) consumeSelfBlood(before, after float64) float64 {
	p := &f.gems.powerEffects
	if p.selfBlood <= 0 || before <= after {
		return after
	}
	extra := min(p.selfBlood, before-after, max(0, after))
	p.selfBlood -= extra
	f.gems.add("SelfCorruptedBloodLoss", extra)
	return after - extra
}

// KeywordPopups, Volatility. Новая порция откладывает общий взрыв.
// Ограничение частоты относится к получению порции, а не к каждому заряду.
type volatility struct {
	enabled                               bool
	amount, ready, detonate, until, chaos float64
}

func (f *fight) addVolatility(n float64) {
	p := &f.gems.powerEffects
	if n <= 0 || p.amount >= 200 || f.now+timeEpsilon < p.ready {
		return
	}
	gain := min(n, 200-p.amount)
	p.amount += gain
	p.ready = f.now + .1
	p.detonate = f.now + 4
	f.gems.add("VolatilityGained", gain)
}

func (f *fight) detonateVolatility() {
	p := &f.gems.powerEffects
	if f.dead || p.amount == 0 || p.detonate > f.now+timeEpsilon {
		return
	}
	p.chaos, p.until = p.amount, f.now+10
	p.amount, p.detonate = 0, 0
	s := f.gems.stats
	raw := 100 * p.chaos
	hit := native.SelfPhysicalHit(raw, s, p.mods)
	f.gems.add("VolatilityExplosions", 1)
	f.gems.add("VolatilityRawDamage", raw)
	f.gems.add("VolatilityTaken", hit)
	f.receiveSelfHit(hit)
}

func (f *fight) receiveSelfHit(hit float64) {
	s := f.gems.stats
	shield := f.shieldPool()
	start := *shield
	p := &defenceSeries{at: f.now, shield: start}
	if f.defence != nil {
		p = &f.defence.series
	}
	p.life, p.mana = f.life.current+1, f.mana.current
	p.spendHit(hit, 0, s)
	*shield = p.shield
	f.lostFullShield(start)
	p.life = f.consumeSelfBlood(f.life.current+1, p.life)
	f.life.lost += max(0, f.life.current+1-p.life)
	f.mana.lost += max(0, f.mana.current-p.mana)
	f.air.crossing(f.mana.current, p.mana, f.now)
	f.mana.current, f.life.current = p.mana, max(0, p.life-1)
	if p.life <= 0 {
		f.dead = true
		s["DefenceDeathSeconds"] = f.now
		s["CharacterDeathPct"] = 100
	}
}
