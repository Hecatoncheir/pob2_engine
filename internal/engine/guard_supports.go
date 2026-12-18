package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

var guardOps = map[string]supportOp{
	"gain_X_tasalios_perfection_on_perfect_timing":                                                                             flat("TasalioGain"),
	"support_mothers_ward_base_duration_ms":                                                                                    flat("AllyGuardMS"),
	"supported_skill_grants_shatter_fang_to_you_and_allies_in_presence_for_base_X_ms_on_freeze":                                flat("FangDurationMS"),
	"knights_legacy_non_active_blocking_melee_skill_damage_+%_final_to_grant_if_active_blocked_with_supported_skills_recently": flat("MountainMelee"),
	"support_knights_legacy_heavy_stun_threshold_+%_final_while_performing_action":                                             more("HeavyStunThresholdAction"),
	"ancestral_advantage_ancestrally_boost_next_X_attacks_on_consuming_parried":                                                flat("ParryBoosts"),
	"ancestral_advantage_cooldown_ms":                                                                                          flat("ParryBoostCooldown"),
	"ancestral_advantage_duration_ms":                                                                                          flat("ParryBoostMS"),
	"return_%_of_maximum_mana_as_lightning_damage_to_attacker_while_channelling":                                               flat("ChannelThorns"),
}

type guardEffects struct {
	fang, mountain                buffWindow
	rhythm, expires, boosts, next float64
	channel                       *damageGroup
	channelEnd                    float64
	retention                     remainder
}

// GemStatDescriptions, gain_X_tasalios_perfection_on_perfect_timing.
// Потеря ритма относится и к неудачным применениям других умений.
func (f *fight) tasalio(g *damageGroup, perfect bool) float64 {
	v := &f.gems.guardEffects
	gain := g.bonus("TasalioGain")
	if !perfect {
		v.rhythm = 0
		return 1
	}
	if gain <= 0 {
		return 1
	}
	v.rhythm = min(3, v.rhythm+gain)
	s := f.gems.stats
	s["TasalioPeak"] = max(s["TasalioPeak"], v.rhythm)
	s["TasalioDamageMorePct"] = 15 * v.rhythm
	s["TasalioNextWindowMS"] = g.damage.Stats["PerfectWindowMS"] * math.Pow(.5, v.rhythm)
	return 1 + .15*v.rhythm
}

func (f *fight) fangFrozen(g *damageGroup) {
	ms := g.bonus("FangDurationMS")
	if ms <= 0 {
		return
	}
	gain := math.Floor(f.rage.current / 2)
	f.gems.guardEffects.fang.start(f.now, f.seconds, ms, gain)
	f.gems.add("ShatterFangFreezes", 1)
}

func (f *fight) mountainBlock(g *damageGroup) {
	if g == nil {
		return
	}
	pct := g.bonus("MountainMelee")
	if pct <= 0 {
		return
	}
	f.gems.guardEffects.mountain.start(f.now, f.seconds, 4000, pct)
}

func (f *fight) mountainHit(g *damageGroup) float64 {
	pct := f.gems.guardEffects.mountain.at(f.now)
	if pct <= 0 || g.minion || g.damage.Stats["RaisedShield"] > 0 || !clientmeta.HasTag(g.id, "Melee") {
		return 1
	}
	if h := f.gems.guard; h != nil && h.grantedClock != nil && g == h.hit {
		return 1
	}
	f.gems.add("MountainBoostedHits", 1)
	return 1 + pct/100
}

func (f *fight) consumedParry(g *damageGroup, weight float64) {
	v := &f.gems.guardEffects
	n := g.bonus("ParryBoosts")
	if n == 0 || v.next > f.now+timeEpsilon || v.retention.take(weight) <= 0 {
		return
	}
	v.boosts = n
	v.next = f.now + g.bonus("ParryBoostCooldown")/1000
	v.expires = f.now + g.bonus("ParryBoostMS")/1000
	f.gems.add("ParryBoostsGained", n)
}

func (f *fight) nextParryBoost(g *damageGroup) bool {
	v := &f.gems.guardEffects
	if f.now >= v.expires || v.boosts < 1 {
		return false
	}
	if !clientmeta.HasTag(g.id, "Strike") && !clientmeta.HasTag(g.id, "Slam") {
		return false
	}
	v.boosts--
	f.gems.add("ParryBoostsUsed", 1)
	return true
}

func (f *fight) prepareGuardSupport(m build.Model, r *calculation.Result, g *damageGroup) {
	if g.bonus("ChannelThorns") > 0 && m.Config["incomingMelee"].Value == "true" {
		g.support.thornOnChannel = manaThorns(g, r.Stats["Mana"])
		r.Stats["ChannelLightningThorns"] = g.support.thornOnChannel.Total()
	}
	if g.bonus("TasalioGain") > 0 {
		assumption(r, g.id, "Ступень ритма действует с идеального выпуска. Для каждой ступени следующее окно уменьшается вдвое. Успех задаётся в условиях боя.")
	}
}

// Охват Арбитра относится только к союзникам. Оборона не прибавляется
// к жизни владельца. За несколько аур берём один сильнейший эффект.
func (f *fight) allyGuard(g *damageGroup) {
	ms := g.bonus("AllyGuardMS")
	if ms <= 0 {
		return
	}
	s := f.gems.stats
	s["AllyGuardGranted"] = math.Floor(s["Life"] * .1)
	s["AllyGuardSeconds"] = ms / 1000
	s["AllyGuardGrants"] = math.Floor((f.seconds + timeEpsilon) / 6)
}

func manaThorns(g *damageGroup, mana float64) native.HitParts {
	mods := g.damage.Mods
	scope := native.HitScope("thorns", "lightning")
	base := mana * g.bonus("ChannelThorns") / 100
	amount := mods.Resolve("ThornsDamage", scope)
	damage := mods.Resolve("Damage", scope)
	amount.Increased += damage.Increased
	amount.MoreFactor *= damage.MoreFactor
	crit := min(100, mods.Resolve("ThornsCritChance", nil).Apply(0, modifier.Exact))
	bonus := mods.Resolve("ThornsCritBonus", nil).Apply(clientmeta.CritBonus(), modifier.Exact)
	raw := amount.Apply(base, modifier.Exact) * (1 + crit*bonus/10000)
	hit := thornHit{stats: map[string]float64{"LightningAverage": raw}}
	return hit.parts(g.damage.Target)
}

func (f *fight) channelAttacked() {
	v := &f.gems.guardEffects
	if f.now > v.channelEnd+timeEpsilon || v.channel == nil {
		return
	}
	u := &v.channel.support
	if u.thornOnChannel.Total() <= 0 {
		return
	}
	u.channelReturns.AddScaled(u.thornOnChannel, 1)
	f.gems.add("ChannelThornHits", 1)
}

func (g *damageGroup) addReturnDamage(s map[string]float64, p *native.Contribution) {
	if s["RotationSeconds"] <= 0 {
		return
	}
	hits := g.support.channelReturns
	p.Parts.AddScaled(hits, 1/s["RotationSeconds"])
	p.Hits += hits.Total() / s["RotationSeconds"]
}

func (t *gemTimeline) finishGuardEffects() {
	v := t.guardEffects
	if v.fang.uptime > 0 {
		t.add("ShatterFangSeconds", v.fang.uptime)
		t.add("ShatterFangColdPct", v.fang.value)
	}
	if v.mountain.uptime > 0 {
		t.add("MountainMeleeSeconds", v.mountain.uptime)
		t.add("MountainMeleeMorePct", v.mountain.value)
	}
	if v.rhythm > 0 {
		t.add("TasalioRemaining", v.rhythm)
	}
}
