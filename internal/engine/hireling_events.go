package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Отдельная группа хранит перезарядки и вероятности вложенной атаки.
// В общий список умений попадает только её вклад через самого компаньона.
func (g *damageGroup) supportOwner() *damageGroup {
	if g.pet != nil && g.pet.hireling != nil && g.pet.hireling.hit != nil {
		return g.pet.hireling.hit
	}
	return g
}

func (p *fightingPet) prepareHirelingHit(m build.Model, g *damageGroup) {
	gem, ok := socketedAttack(m.Groups[g.index-1].Gems)
	if !ok {
		return
	}
	h := p.hireling
	s := g.damage.Stats
	d := native.SkillDamage{Target: singleTarget(g.damage.Target), Mods: hirelingMods(g.damage.Mods)}
	d.Stats = map[string]float64{"HitChance": 100, "CritChance": p.base.chance, "CritBonus": p.base.bonus,
		"PhysicalAverage": p.base.bleedBase, "ChaosAverage": p.base.average - p.base.bleedBase,
		"EffectiveGemLevel": float64(gem.Level)}
	d.Mods.Add("CritBonus", modifier.Base, p.base.bonus, "companion")
	for _, el := range []string{"Fire", "Lightning"} {
		amount := configured(m, "companion"+el+"Damage", 0)
		if amount <= 0 {
			continue
		}
		for _, prefix := range []string{"AddedMin.", "AddedMax."} {
			d.Mods.Add(prefix+strings.ToLower(el), modifier.Base, amount, "companion")
		}
		before := p.base.average
		p.base.add(d.Target, el, d.Mods.Resolve("Damage", nil).Apply(amount*s["PetMultiplier"], modifier.Exact))
		d.Stats[el+"Average"] = p.base.average - before
	}
	d.Stats["AverageDamage"] = p.base.average
	s["MinionAverageDamage"] = p.base.average
	h.hit = &damageGroup{index: g.index, id: gem.ID, damage: d, companion: h}
	h.cost = math.Floor(math.Nextafter(s["HirelingManaBase"]*supportCost(g.damage.Mods), math.Inf(1)))
	s["HirelingManaCost"] = h.cost
}

func supportCost(mods modifier.List) float64 {
	mult := 1.
	for _, m := range mods {
		if m.Stat == "ManaCost" && m.Kind == modifier.More && strings.HasPrefix(m.Source, "gem.") {
			mult *= 1 + m.Value/100
		}
	}
	return mult
}

// Оружие, бонусы атаки и чары героя не участвуют даже в дочерних взрывах.
func hirelingMods(source modifier.List) modifier.List {
	var result modifier.List
	for _, m := range source {
		switch m.Stat {
		case "MinionDamage", "CompanionDamage":
			result.Add("Damage", m.Kind, m.Value, "companion")
		case "MinionPhysicalDamage":
			result.Add("Damage.physical", m.Kind, m.Value, "companion")
		case "MinionCritChance":
			result.Add("CritChance", m.Kind, m.Value, "companion")
		case "IgniteRefresh", "FrostfireBoost", "FrostfireExtra", "CannotShock", "CannotFreeze", "CanElectrocute":
			if strings.HasPrefix(m.Source, "gem.") {
				result = append(result, m)
			}
		}
	}
	return result
}

func (f *fight) startHireling(g *damageGroup) {
	h := g.pet.hireling
	if h.hit == nil {
		return
	}
	for _, child := range h.hit.children {
		child.hit.companion = h
	}
	h.remaining = h.mana
	h.last = math.Inf(-1)
	h.schedule(f, g)
}

func (h *hireling) schedule(f *fight, g *damageGroup) {
	if g.pet.ordinary >= eventLimit || h.interval <= 0 {
		return
	}
	start := f.now
	if h.remaining < h.cost {
		start += h.waitMana(h.remaining)
		h.remaining = h.cost
	}
	end := start + h.interval
	if end > min(f.seconds, g.pet.uptime)+timeEpsilon {
		return
	}
	f.queueAttack(scheduledAttack{at: end, event: func(f *fight) {
		if f.dead || f.now > g.pet.uptime+timeEpsilon {
			return
		}
		bonus := h.complete(start)
		g.pet.ordinary++
		h.strike(f, g, bonus)
		h.schedule(f, g)
	}})
}

func (h *hireling) complete(start float64) float64 {
	h.remaining = min(h.mana, h.remaining-h.cost+h.interval*h.regen)
	recent := start-h.last < 8
	h.last = start
	if h.recent > 0 && recent {
		h.boosted++
		return 1 + h.recent
	}
	return 1
}

func (h *hireling) strike(f *fight, owner *damageGroup, weight float64) {
	g := h.hit
	weight *= f.morriganFactor(g)
	h.weight += weight
	f.record(owner, "hit", weight, 0)
	original := g.damage
	g.damage = g.damage.Scaled(weight)
	f.consumeGemStates(g)
	f.childHits(g, 0, 0)
	h.kill(f)
	if f.gems.track {
		f.igniteEvent(g, 0)
	}
	if g.damage.ShockBase() > 0 || g.bonus("CanElectrocute") > 0 {
		h.lightning(f)
	}
	g.damage = original
}

func (h *hireling) kill(f *fight) {
	g := h.hit
	if g.index != f.rewards.main || f.rewards.kills.limit == 0 {
		return
	}
	kills := f.rewards.kills.due(f)
	for _, v := range g.children {
		if v.kill != nil {
			v.killHit(f, g, kills)
		} else if v.qualify {
			v.trigger(f, kills)
		}
	}
}

func (h *hireling) lightning(f *fight) {
	g := h.hit
	gauge := &f.hazards.electric
	previous := gauge.count
	if g.bonus("CanElectrocute") > 0 {
		gauge.hit(f.now, g.damage, 1, 1)
	}
	chance, seconds := g.damage.ShockWindow()
	shock := h.shocks.take(chance) > 0
	if shock {
		f.gems.shockUntil = f.now + seconds
	}
	f.fireElectricEvents(g, shock, gauge.count > previous, seconds)
}

func (h *hireling) addElements(out *native.Contribution, s map[string]float64, count int, seconds float64) {
	if count == 0 {
		return
	}
	d := h.hit.damage.Scaled(h.weight / float64(count))
	part := d.Calculate(float64(count)/seconds, nil)
	out.Ignite = part.Ignite
	out.Shock = part.Shock
	h.hit.applyBurnBonus(out, s)
}
