package engine

import (
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const pactSacrifice = "skeletal_chains_aoe_%_health_dealt_as_chaos_damage"

func (e skillEvent) darkPact(m build.Model, r *calculation.Result) {
	s := r.Stats
	s["DarkPactSacrificePct"] = e.value(pactSacrifice)
	s["DarkPactSelfMorePct"] = e.value("skeletal_chains_no_minions_damage_+%_final")
	s["DarkPactMinions"] = configured(m, "pactMinions", configured(m, "minionCount", 0))
	assumption(r, e.source, "Тёмный договор задевает цель одной волной. Ближайшие приспешники расходуются по очереди без восстановления и возрождения. Последняя жертва ограничена остатком их здоровья. Затем герой жертвует своим здоровьем.")
}

func preparePact(m build.Model, r *calculation.Result) {
	s := r.Stats
	pct := s["DarkPactSacrificePct"]
	if pct <= 0 {
		return
	}
	s["DarkPactSelfCost"] = math.Floor(s["Life"] * pct / 100)
	if s["DarkPactMinions"] <= 0 {
		return
	}
	base := r.Modifiers.Resolve("MinionLife", nil).Apply(configured(m, "minionLifeBase", 0), modifier.Floor)
	life := math.Floor(configured(m, "alliedMinionLife", base))
	if life <= 0 {
		missing(r, "minionLifeBase", "Для Тёмного договора задайте здоровье приспешника или укажите ноль доступных жертв. Пока учтён только базовый урон.")
		return
	}
	s["DarkPactMinionLife"] = life
	s["DarkPactMinionCost"] = math.Floor(life * pct / 100)
}

func pactRange(r *calculation.Result, amount float64, self bool) {
	addRange(r, "chaos", weaponStats{Min: amount, Max: amount}, 1, "DarkPactPlayer")
	if self {
		r.Modifiers.Add("Damage.hit", modifier.More, r.Stats["DarkPactSelfMorePct"], "DarkPactPlayer")
	}
}

// Для последней жертвы и перехода к герою пересчитываем каждый тип урона
// с исходными прибавками и конверсией. Число попаданий остаётся тем же.
func pactVariant(r *calculation.Result, kind, element, prefix string, amount float64) {
	v := *r
	v.Stats = maps.Clone(r.Stats)
	v.Modifiers = slices.Clone(r.Modifiers)
	pactRange(&v, amount, prefix == "DarkPactSelf")
	hit, err := combinedHit(&v, kind, element)
	if err != nil {
		warn(r, "DarkPact", err.Error())
		return
	}
	r.Stats[prefix+"AverageDamage"] = hit.Average
	for _, part := range damageElements {
		key := part + "Average"
		r.Stats[prefix+key] = v.Stats[key]
	}
}

func pactHits(r *calculation.Result, kind, element string) {
	s := r.Stats
	if s["DarkPactSacrificePct"] <= 0 {
		return
	}
	if s["DarkPactMinions"] <= 0 {
		pactRange(r, s["DarkPactSelfCost"], true)
		return
	}
	cost := s["DarkPactMinionCost"]
	if cost <= 0 {
		return
	}
	pactVariant(r, kind, element, "DarkPactSelf", s["DarkPactSelfCost"])
	if last := math.Mod(s["DarkPactMinionLife"], cost); last > 0 {
		pactVariant(r, kind, element, "DarkPactLast", last)
	}
	pactRange(r, cost, false)
}

type pactVictims struct {
	deaths, spent float64
}

func (p pactVictims) heroCost(s map[string]float64) float64 {
	if p.deaths < s["DarkPactMinions"] {
		return 0
	}
	return s["DarkPactSelfCost"]
}

func (f *fight) sacrificePact(g *damageGroup) {
	s := g.damage.Stats
	if s["DarkPactSacrificePct"] <= 0 {
		return
	}
	g.pactHit = ""
	if f.victims.deaths >= s["DarkPactMinions"] {
		cost := s["DarkPactSelfCost"]
		f.life.spend(cost)
		f.gems.add("DarkPactSelfLifeSpent", cost)
		f.gems.add("DarkPactSelfUses", 1)
		if s["DarkPactMinions"] > 0 {
			g.pactHit = "DarkPactSelf"
		}
		return
	}
	cost := s["DarkPactMinionCost"]
	if cost <= 0 {
		return
	}
	paid := min(cost, s["DarkPactMinionLife"]-f.victims.spent)
	if paid < cost {
		g.pactHit = "DarkPactLast"
	}
	f.victims.spent += paid
	f.gems.add("DarkPactMinionLifeSpent", paid)
	f.gems.add("DarkPactMinionUses", 1)
	if f.victims.spent >= s["DarkPactMinionLife"] {
		f.victims.spent = 0
		f.victims.deaths++
		f.gems.add("DarkPactDeaths", 1)
	}
}

func (g *damageGroup) applyPact(factor float64) {
	if g.pactHit == "" {
		return
	}
	if g.pactWeights == nil {
		g.pactWeights = make(map[string]float64)
	}
	s := maps.Clone(g.damage.Stats)
	for _, part := range damageElements {
		key := part + "Average"
		delta := s[g.pactHit+key] - s[key]
		if delta == 0 {
			continue
		}
		g.pactWeights[key] += delta * factor
		s[key] += delta
		s["AverageDamage"] += delta
	}
	g.damage.Stats = s
}

func (g *damageGroup) meanPact(d native.SkillDamage) native.SkillDamage {
	if len(g.pactWeights) == 0 {
		return d
	}
	d.Stats = maps.Clone(d.Stats)
	for _, part := range damageElements {
		key := part + "Average"
		delta := g.pactWeights[key] / g.strikes
		if delta == 0 {
			continue
		}
		d.Stats[key] += delta
		d.Stats["AverageDamage"] += delta
	}
	return d
}
