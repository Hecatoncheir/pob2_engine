package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Команду оплачивает персонаж. Удар и отдельный яд остаются источниками
// приспешника и не дают персонажу похищение или энергию.
type specialAttack struct {
	group                                        *damageGroup
	rule                                         clientmeta.Special
	ready, cost, start, count, cloudEnd, gasTime float64
	primed, detonate                             bool
	hitDPS, specialDPS, gasDPS                   float64
}

func (f *fight) prepareSpecials(m build.Model, r *calculation.Result, groups []*damageGroup) {
	if m.Config["minionSpecial"].Value != "true" {
		return
	}
	for _, g := range groups {
		v, ok := clientmeta.Summon(g.id)
		if !ok || v.Special.Kind == "" || g.rate == 0 {
			continue
		}
		a := &specialAttack{group: g, rule: v.Special, primed: f.charges.primed, detonate: m.Config["detonateGas"].Value == "true"}
		if a.rule.CastMS > 0 {
			if !a.commandCost() {
				warn(r, fmt.Sprintf("gem.%d.command", g.index), "Неизвестны затраты команды этого уровня.")
				continue
			}
			f.specials = append(f.specials, a)
		}
		g.special = a
	}
}

func (a *specialAttack) commandCost() bool {
	g := a.group
	mana, ok := a.rule.Mana[int(g.damage.Stats["MinionGemLevel"])]
	mana = g.damage.Mods.Resolve("ManaCost", nil).Apply(mana, modifier.Exact)
	a.cost = g.damage.Mods.Resolve("SkillCost", nil).Apply(mana, modifier.Floor)
	return ok
}

func (f *fight) nextCommand() *specialAttack {
	var best *specialAttack
	for _, a := range f.specials {
		if best == nil || a.ready < best.ready {
			best = a
		}
	}
	return best
}

func (f *fight) command(a *specialAttack) {
	complete := f.now + a.rule.CastMS/1000
	a.ready = f.seconds
	if complete > f.seconds+1e-9 {
		return
	}
	if f.mana.current+1e-9 < a.cost {
		f.missed++
		a.ready = complete
		f.until(min(complete, f.seconds))
		return
	}
	f.mana.spend(a.cost)
	f.until(min(complete, f.seconds))
	a.start = f.now
	a.count++
	if a.rule.Kind == "rage" {
		return
	}
	a.ready = f.now + a.rule.CooldownMS/1000
	if !a.detonate {
		// Несколько газовых облаков на одной цели не суммируют яд.
		end := min(f.seconds, f.now+a.rule.CloudMS/1000)
		a.gasTime += max(0, end-max(f.now, a.cloudEnd))
		a.cloudEnd = end
	}
}

func (a *specialAttack) finish(s map[string]float64, seconds float64) {
	stats := a.group.damage.Stats
	a.hitDPS = stats["MinionDPS"]
	switch a.rule.Kind {
	case "boneshatter":
		a.brute(seconds)
	case "gas":
		a.sniper(seconds)
	case "rage":
		a.reaver(s, seconds)
	}
	s["MinionSpecialUses"] += a.count
	s["MinionCommandMana"] += a.count * a.cost
}

func (a *specialAttack) brute(seconds float64) {
	stats := a.group.damage.Stats
	rate := stats["MinionAttackRate"]
	n := stats["MinionCount"]
	count := min(math.Floor(seconds*rate), math.Ceil(seconds*1000/a.rule.CooldownMS))
	a.count = n * count
	multiplier := a.rule.Hit
	if a.primed {
		multiplier += a.rule.Wave
	}
	hit := stats["MinionAverageDamage"] * (1 - a.group.damage.Target.Resist["Physical"]/100)
	a.specialDPS = a.count * hit * multiplier / 10000 / seconds
	a.hitDPS += a.specialDPS - a.count*hit/seconds
}

func (a *specialAttack) sniper(seconds float64) {
	stats := a.group.damage.Stats
	resist := a.group.damage.Target.Resist
	hit := stats["MinionAverageDamage"]
	physical := hit * (1 - resist["Physical"]/100)
	a.specialDPS = physical * a.rule.Hit / 10000 * a.count / seconds
	if a.detonate {
		a.specialDPS += hit * a.rule.Explosion / 10000 * (1 - resist["Fire"]/100) * a.count / seconds
	} else {
		a.gasDPS = hit * a.rule.Cloud / 10000 * clientmeta.Ailments().PoisonPct / 100 * (1 - resist["Chaos"]/100) * a.gasTime / seconds
	}
	// Один стрелок заменяет обычную атаку выстрелом по команде.
	a.hitDPS = max(0, a.hitDPS-physical*a.count/seconds) + a.specialDPS
}

func (a *specialAttack) reaver(s map[string]float64, seconds float64) {
	if a.count == 0 {
		return
	}
	stats := a.group.damage.Stats
	speed := stats["MinionAttackRate"]
	if speed <= 0 {
		return
	}
	rule := clientmeta.Recovery()
	base := stats["MinionAverageDamage"] * stats["MinionCount"] * (1 - a.group.damage.Target.Resist["Physical"]/100)
	initial := a.group.damage.Mods.Resolve("MinionAttackSpeed", nil).Increased
	rage, ready := 0.0, 0.0
	// Считаем интервалы атак до предела, затем скорость постоянна.
	for t := a.start; t < seconds; {
		rate := speed * (100 + initial + a.rule.SpeedPerRage*rage) / (100 + initial)
		if rage >= rule.RageLimit {
			a.specialDPS += (seconds - t) * rate * base * (1 + rage*rule.RageDamage/100) / seconds
			break
		}
		t += 1 / rate
		a.specialDPS += min(1, max(0, 1+(seconds-t)*rate)) * base * (1 + rage*rule.RageDamage/100) / seconds
		if t+1e-9 >= ready && t <= seconds {
			rage = min(rule.RageLimit, rage+a.rule.RageOnHit)
			ready = t + rule.RageInterval
		}
	}
	s["MinionRage"] = max(s["MinionRage"], rage)
	a.hitDPS = a.hitDPS*a.start/seconds + a.specialDPS
}
