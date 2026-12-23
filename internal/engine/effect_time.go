package engine

import (
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type dotWindow struct {
	parts                      native.HitParts
	end, seconds, decay, extra float64
}

// Повторное применение обновляет срок действия, не дублируя предыдущий интервал.
func (v *dotWindow) apply(now, duration, end float64) {
	until := min(end, now+duration)
	v.seconds += max(0, until-max(now, v.end))
	v.end = max(v.end, until)
}

func (g *damageGroup) prepareDot(m build.Model, r *calculation.Result) {
	if g.damage.DotType == "" || g.damage.Stats["DotDPS"] <= 0 {
		return
	}
	chains := clientmeta.Actions(g.id)
	if len(chains) == 0 {
		return
	}
	a := chains[0].Root
	level := int(g.damage.Stats["EffectiveGemLevel"])
	if level == 0 {
		level = m.Groups[g.index-1].Gems[0].Level
	}
	v := &dotWindow{}
	for _, p := range a.Parts {
		vals := p.Values[level]
		v.decay += g.damage.Mods.Resolve("DecayInflicted", nil).Apply(p.Value(level, "base_decay_to_inflict_per_minute")/60, modifier.Exact)
		if p.ID == "ContagionPlayer" {
			limit := p.Value(level, poisonSpreadLimit)
			r.Stats["ContagionPoisonSpreadLimit"] = limit
			r.Stats["ContagionTargetsPerPoison"] = poisonTargets(m, limit)
			n := configured(m, "contagionSpreads", 0)
			gain := min(n*p.Stats["contagion_spread_magnitude_+%_final"], p.Stats["contagion_maximum_spread_magnitude_+%_final"])
			g.damage.Stats["DotDPS"] *= 1 + gain/100
			r.Stats["ContagionSpreadPct"] = gain
		}
		if p.ID == "TornadoPlayer" {
			v.extra = g.tornado(m, &v.parts, vals["active_skill_base_elemental_damage_to_deal_per_minute"]/60)
		}
	}
	g.dot = v
	assumption(r, "rotation.duration", "Периодический урон действует с завершения применения до истечения эффекта или конца боя. Обновления не складываются. Для переходов инфекции и стихийной земли используются условия боя.")
}

func (g *damageGroup) tornado(m build.Model, parts *native.HitParts, base float64) float64 {
	extra := 0.0
	for _, element := range []string{"Fire", "Cold", "Lightning"} {
		if m.Config["tornado"+element].Value != "true" {
			continue
		}
		scope := modifier.Scope{"spell": true, "dot": true, "elemental": true, strings.ToLower(element): true}
		amount := g.damage.Mods.Resolve("Damage", scope).Apply(base, modifier.Exact)
		amount *= 1 - g.damage.Target.Resist[element]/100
		extra += amount
		parts.Add(element, amount)
	}
	return extra
}

func (g *damageGroup) dotDPS(s map[string]float64) float64 {
	v := g.dot
	pct := v.seconds / s["RotationSeconds"]
	s["DotActiveSeconds"] += v.seconds
	s["DecayApplied"] += v.seconds * v.decay
	s["TornadoElementalDPS"] += v.extra * pct
	return pct * (g.damage.OngoingDPS() + v.extra)
}
