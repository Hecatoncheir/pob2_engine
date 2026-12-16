package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Счётчик оплаты принадлежит группе. Само усиление общее для чар
// персонажа и обновляет время действия при следующем срабатывании.
func (f *fight) manaSurge(g *damageGroup, cost float64) {
	threshold := g.bonus("SurgeCostPct") * g.damage.Stats["Mana"] / 100
	if threshold <= 0 || cost <= 0 || f.passive.stats["ArcaneSurge"] > 0 {
		return
	}
	u := &g.support
	u.surgeMana += cost
	if u.surgeMana+timeEpsilon < threshold {
		return
	}
	u.surgeMana = math.Mod(u.surgeMana+timeEpsilon, threshold)
	u.surges++
	f.passive.surge.add(f.now+g.bonus("SurgeMS")/1000, 1)
}

type combatControl struct {
	dazedUntil, applications, breaks, dazeTime float64
	physicalCrit                               remainder
}

func (f *fight) daze(g *damageGroup, duration float64) {
	c := &f.control
	duration = g.damage.Mods.Resolve("DazeDuration", nil).Apply(duration, modifier.Exact)
	end := min(f.seconds, f.now+duration)
	c.dazeTime += max(0, end-max(f.now, c.dazedUntil))
	c.dazedUntil = max(c.dazedUntil, end)
	c.applications++
}

func (f *fight) tryDaze(g *damageGroup) {
	d := g.damage
	if d.ExpectedHits() <= 0 || g.bonus("CannotDaze") > 0 {
		return
	}
	if ms := g.bonus("WarcryDazeMS"); ms > 0 && g.bonus("WarcryDaze") > 0 {
		f.daze(g, ms/1000)
		return
	}
	if d.Stats["DazeChance"] >= 100 || g.bonus("OpeningDaze") > 0 && f.control.applications == 0 {
		f.daze(g, clientmeta.Hazards().DazeSeconds)
	}
	if g.bonus("SpellDaze") > 0 && d.Stats["PhysicalAverage"] > 0 {
		if f.control.physicalCrit.take(d.ExpectedHits()*d.Stats["CritChance"]/100) > 0 {
			f.daze(g, clientmeta.Hazards().DazeSeconds)
		}
	}
}

func (f *fight) breakDaze(g *damageGroup) {
	if g.bonus("DazeOnBreak") > 0 && g.bonus("CannotDaze") == 0 {
		f.control.breaks++
		f.daze(g, g.bonus("DazeBreakMS")/1000)
	}
}

func (c combatControl) report(s map[string]float64) {
	if c.applications > 0 {
		s["DazeApplications"] = c.applications
		s["DazeSecondsInRotation"] = c.dazeTime
		s["DazesOnBreak"] = c.breaks
	}
}

func killCharges(resource string) supportOp {
	return func(a supportAction, v float64) {
		key := "base" + resource + "OnKill"
		n := a.input(key)
		a.r.Stats[resource+"KillMultiplier"] = 1 + v/100
		if n == 0 && a.input("baseKills") > 0 {
			assumption(a.r, a.source, "Укажите базовое число зарядов за убийство для расчёта поступления зарядов флакона или оберега.")
		}
		if n > 0 {
			gain := n * v / 100
			flat("Kill"+resource)(a, gain)
		}
	}
}

func (f *fight) awardKill(bonus float64, onKill bool) {
	p := &f.passive
	for _, resource := range []string{"LifeFlask", "ManaFlask", "Charm"} {
		amount := bonus
		if onKill {
			amount += p.killResources[resource]
		}
		if amount <= 0 {
			continue
		}
		p.stats[resource+"BonusChargesOnKill"] += amount
		if resource == "ManaFlask" {
			gain := min(amount, max(0, p.stats["ManaFlaskCapacity"]-f.chargeFlask))
			f.chargeFlask += gain
			p.stats["ManaFlaskRestoredOnKill"] += gain
		}
	}
}

func (f *fight) prepareBounty(mods modifier.List) {
	p := &f.passive
	p.bounty = mods.Resolve("KillBounty", nil).Base
	p.bountyLate = mods.Resolve("KillBountyLate", nil).Base
	p.killResources = map[string]float64{}
	for _, name := range []string{"LifeFlask", "ManaFlask", "Charm"} {
		p.killResources[name] = mods.Resolve("Kill"+name, nil).Base
	}
}

var targetOps = map[string]supportOp{
	"cannot_daze":                      flat("CannotDaze"),
	"consume_enemy_daze_to_always_hit": flat("ConsumeDaze"),
	"consume_parry_debuff_on_hit_to_gain_X_frenzy_charges":                         flat("RetortFrenzy"),
	"base_cannot_apply_parried":                                                    flat("CannotParry"),
	"support_vampiric_strikes_empower_after_x_ms":                                  func(a supportAction, v float64) { flat("VampiricInterval")(a, v/1000) },
	"support_arcane_surge_base_duration_ms":                                        flat("SurgeMS"),
	"support_arcane_surge_gain_buff_on_%_of_maximum_mana_use_threshold":            flat("SurgeCostPct"),
	"daze_on_hit_vs_enemies_at_full_life":                                          when("enemyFullLife", flat("OpeningDaze")),
	"support_dazed_cry_duration_ms":                                                flat("WarcryDazeMS"),
	"support_apply_daze_on_warcry":                                                 flat("WarcryDaze"),
	"spell_daze_on_critical_hit_dealing_physical_damage":                           flat("SpellDaze"),
	"support_daze_break_duration_ms":                                               flat("DazeBreakMS"),
	"support_apply_daze_on_armour_break":                                           flat("DazeOnBreak"),
	"support_life_flask_charges_gained_+%_final_from_killing_blow":                 killCharges("LifeFlask"),
	"support_mana_flask_charges_gained_+%_final_from_killing_blow":                 killCharges("ManaFlask"),
	"support_charm_charges_gained_+%_final_from_killing_blow":                      killCharges("Charm"),
	"gain_X_flask_and_charm_charges_on_kill":                                       flat("KillBounty"),
	"gain_X_flask_and_charm_charges_after_4_seconds_after_on_kill":                 flat("KillBountyLate"),
	"support_crazed_minions_minion_damage_+%_final_if_revived_recently":            when("minionsRevivedRecently", more("MinionDamage")),
	"support_crazed_minions_revived_recently_visual":                               when("minionsRevivedRecently", metric("RevivedMinions")),
	"support_undead_minion_damage_+%_final_per_different_persistent_undead_minion": perCounter("persistentUndeadTypes", more("MinionDamage")),
}
