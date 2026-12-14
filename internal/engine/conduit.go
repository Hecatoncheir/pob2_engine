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

// PassiveSkills и KeywordPopups клиента 27353744. Резервирование
// ограничивает доступную ману, но не меняет порог и потери от максимума.
func conduit(m build.Model, r *calculation.Result) {
	s := r.Stats
	if loss := r.Modifiers.Resolve("ManaLossPct", nil).Base; loss > 0 {
		s["ManaLossPerSecond"] = s["Mana"] * loss / 100
	}
	if !r.Modifiers.Resolve("Conduit", nil).Known {
		return
	}
	scale := math.Floor(s["Mana"]/100) * r.Modifiers.Resolve("UnholyMightPerMana", nil).Base
	s["ConduitGainPct"] = 30 * (1 + scale/100)
	if m.Config["unholyMight"].Value == "true" {
		r.Modifiers.Add("GainChaos", modifier.Base, s["ConduitGainPct"]-30, "tree.blackenedHeart")
		return
	}
	s["LowManaThreshold"] = s["Mana"] * 35 / 100
	if min(s["ManaUnreserved"], configured(m, "initialMana", s["ManaUnreserved"])) > s["LowManaThreshold"] {
		r.Modifiers.Add("GainChaos", modifier.Base, s["ConduitGainPct"], "tree.conduit")
		s["ConduitActive"] = 1
	}
	assumption(r, "tree.conduit", "Нечестивая мощь проверяется по запасу маны героя в момент попадания. Для союзников в области действия можно включить условие присутствия приспешников.")
}

// Пересчитываем диапазон хаоса во втором состоянии один раз на умение.
// Остальные источники дополнительного урона сохраняются, включая округление.
func conduitHit(r *calculation.Result, kind string) {
	s := r.Stats
	if _, ok := s["LowManaThreshold"]; !ok {
		return
	}
	alt := *r
	alt.Modifiers = slices.Clone(r.Modifiers)
	alt.Modifiers.Add("GainChaos", modifier.Base, s["ConduitGainPct"]*(1-2*s["ConduitActive"]), "tree.conduit.alternate")
	applyGains(&alt)
	var other float64
	if alt.Modifiers.Resolve("DamageMin", modifier.Scope{"chaos": true}).Known {
		hit, err := rollHit(&alt, kind, "chaos")
		if err != nil {
			warn(r, "tree.conduit", err.Error())
			return
		}
		other = hit.Average
	}
	s["ConduitChaosDelta"] = other - s["ChaosAverage"]
}

func (g *damageGroup) conduitDelta(mana float64) float64 {
	s := g.damage.Stats
	if (mana > s["LowManaThreshold"]) == (s["ConduitActive"] == 1) {
		return 0
	}
	return s["ConduitChaosDelta"]
}

func (g *damageGroup) applyConduit(mana, factor float64) {
	delta := g.conduitDelta(mana)
	g.conduitWeight += delta * factor
	g.damage = withChaos(g.damage, delta)
}

func withChaos(d native.SkillDamage, delta float64) native.SkillDamage {
	if delta == 0 {
		return d
	}
	d.Stats = maps.Clone(d.Stats)
	d.Stats["ChaosAverage"] += delta
	d.Stats["AverageDamage"] += delta
	return d
}
