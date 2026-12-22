package engine

import (
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Команду оплачивает персонаж. Удар и отдельный яд остаются источниками
// приспешника и не дают персонажу похищение или энергию.
type specialAttack struct {
	might                                        []presenceWindow
	group                                        *damageGroup
	rule                                         clientmeta.Special
	ready, cost, start, count, cloudEnd, gasTime float64
	primed, detonate                             bool
	commands                                     []float64
	total, extra                                 minionDamage
	gasDPS                                       float64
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
	speed := a.group.damage.Mods.Resolve("CommandSpeed", nil).Apply(1, modifier.Exact)
	complete := f.now + a.rule.CastMS/1000/max(.01, speed)
	a.ready = f.seconds
	if complete > a.group.aliveUntil(f.seconds)+1e-9 {
		return
	}
	if f.mana.current+1e-9 < a.cost {
		f.missed++
		f.poolMisses++
		a.ready = complete
		f.until(min(complete, f.seconds))
		return
	}
	f.mana.spend(a.cost)
	f.air.crossing(f.mana.current+a.cost, f.mana.current, f.now)
	f.until(min(complete, f.seconds))
	if f.dead {
		return
	}
	a.start = f.now
	a.commandMight(f)
	a.count++
	if f.passive.stats != nil {
		f.passive.stats["MinionCommands"]++
	}
	archon := f.passive.commandArchon(f.now)
	if a.rule.Kind == "rage" {
		return
	}
	a.commands = append(a.commands, f.now)
	recovery := a.group.damage.Mods.Resolve("CommandRecovery", nil)
	recovery.Increased += 100 * archon
	a.ready = f.now + a.rule.CooldownMS/1000/max(.01, recovery.Apply(1, modifier.Exact))
	if a.rule.Kind == "roar" {
		a.group.roar.issue(f, a)
		return
	}
	if !a.detonate {
		// Несколько газовых облаков на одной цели не суммируют яд.
		end := min(f.seconds, f.now+a.rule.CloudMS/1000)
		a.gasTime += max(0, end-max(f.now, a.cloudEnd))
		a.cloudEnd = end
	}
}

func (a *specialAttack) finish(s map[string]float64, seconds float64) {
	a.mergeMight(s, seconds)
	end, replaced := a.group.aliveUntil(seconds), 0.0
	switch a.rule.Kind {
	case "boneshatter":
		a.brute(seconds)
		replaced = a.count
	case "gas":
		a.sniper(seconds)
		replaced = a.count
	case "rage":
		if a.count > 0 && a.group.ordinaryDamage() > 0 {
			a.reaver(s, seconds)
			end = a.start
		}
	}
	a.total = a.group.basicMinionDPS(seconds, end, replaced)
	a.total.hits += a.extra.hits
	a.total.chaos += a.extra.chaos
	a.total.fire += a.extra.fire
	a.total.bonus += a.extra.bonus
	s["MinionSpecialUses"] += a.count
	s["MinionCommandMana"] += a.count * a.cost
}

func (a *specialAttack) brute(seconds float64) {
	g := a.group
	rate := g.damage.Stats["MinionAttackRate"]
	n := g.damage.Stats["MinionCount"]
	if rate <= 0 || a.rule.CooldownMS <= 0 || g.ordinaryDamage() == 0 {
		return
	}
	delay := max(1/rate, a.rule.CooldownMS/1000/max(.01, g.damage.Mods.Resolve("MinionCooldown", nil).Apply(1, modifier.Exact)))
	for at := 1 / rate; at <= g.aliveUntil(seconds)+1e-9; at += delay {
		n := g.aliveMinions(at, n)
		if n <= 0 {
			continue
		}
		t := g.targetAt(at)
		damage := g.minionHit(t, a.rule.Hit/10000)
		if a.primed {
			damage += g.minionHit(t, a.rule.Wave/10000)
		}
		factor := a.rule.Hit
		if a.primed {
			factor += a.rule.Wave
		}
		a.extra.commandChaos(g, at, n*factor/10000/seconds)
		a.extra.add(t, n*damage/seconds, 0)
		a.count += n
	}
}

func (a *specialAttack) sniper(seconds float64) {
	g := a.group
	resist := g.damage.Target.Resist
	mult := g.damage.Mods.Resolve("CommandDamage", nil).Apply(1, modifier.Exact)
	hit := g.damage.Stats["MinionAverageDamage"] * mult
	fire := 0.0
	if a.detonate {
		fire = hit * a.rule.Explosion / 10000 * (1 - resist["Fire"]/100)
	} else {
		a.gasDPS = hit * a.rule.Cloud / 10000 * clientmeta.Ailments().PoisonPct / 100 * (1 - resist["Chaos"]/100) * a.gasTime / seconds
	}
	for _, at := range a.commands {
		t := g.targetAt(at)
		factor := a.rule.Hit
		if a.detonate {
			factor += a.rule.Explosion
		}
		a.extra.commandChaos(g, at, factor/10000*mult/seconds)
		a.extra.add(t, g.minionHit(t, a.rule.Hit/10000*mult)/seconds, fire/seconds)
	}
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

	initial := a.group.damage.Mods.Resolve("MinionAttackSpeed", nil).Increased
	effect := 1 + a.group.bonus("MinionRageEffect")/100
	rule.RageDamage *= effect
	rage, ready := 0.0, 0.0
	// Считаем интервалы атак до предела, затем скорость постоянна.
	until := a.group.aliveUntil(seconds)
	for t := a.start; t < until; {
		rate := speed * (100 + initial + a.rule.SpeedPerRage*rage*effect) / (100 + initial)
		if start := stats["MinionUndyingStart"]; start > 0 && t >= start {
			rate *= 1 + a.group.bonus("LastGaspSpeed")/100
		}
		end := min(until, t+1/rate)
		if rage >= rule.RageLimit {
			end = until
		}
		if p := a.group.presence; p != nil {
			weight := p.duration(t, end) * rate * (1 + rage*rule.RageDamage/100) * stats["MinionCount"]
			a.extra.gainChaos(a.group, weight/seconds)
		}
		a.group.intervals(t, end, func(target native.Target, from, to float64) {
			damage := a.group.minionHit(target, 1+rage*rule.RageDamage/100) * stats["MinionCount"]
			a.extra.add(target, (to-from)*rate*damage/seconds, 0)
		})
		t += 1 / rate
		if rage >= rule.RageLimit {
			break
		}
		if t+1e-9 >= ready && t <= until {
			rage = min(rule.RageLimit, rage+a.rule.RageOnHit)
			ready = t + rule.RageInterval
		}
	}
	s["MinionRage"] = max(s["MinionRage"], rage)
}
