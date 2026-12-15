package engine

import (
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Доли берутся от исходных диапазонов после конверсии, до увеличений.
// Полученный урон не становится базой для другой прибавки.
type gains map[string]float64

func damageGains(mods modifier.List) gains {
	g := gains{}
	for _, name := range damageElements {
		g[name] = mods.Resolve("Gain"+name, nil).Base
	}
	g["Lightning"] += mods.Resolve("ExtraLightning", nil).Base
	g["LightningFromCold"] = mods.Resolve("LightningFromCold", nil).Base
	g["FireFromCold"] = mods.Resolve("FireFromCold", nil).Base
	g["LightningAsCold"] = mods.Resolve("LightningAsCold", nil).Base
	g["PhysicalAsChaos"] = mods.Resolve("PhysicalAsExtraChaos", nil).Base
	g["PhysicalAsFire"] = mods.Resolve("PhysicalAsExtraFire", nil).Base
	random := mods.Resolve("GainRandom", nil).Base / 3
	for _, name := range []string{"Cold", "Fire", "Lightning"} {
		g[name] += random
	}
	return g
}

func (g gains) extra(name string, total, physical, lightning, cold float64) float64 {
	v := total * g[name]
	switch name {
	case "Chaos":
		v += physical * g["PhysicalAsChaos"]
	case "Cold":
		v += lightning * g["LightningAsCold"]
	case "Fire":
		v += physical*g["PhysicalAsFire"] + cold*g["FireFromCold"]
	case "Lightning":
		v += cold * g["LightningFromCold"]
	}
	return v / 100
}

func hasGemRange(s map[string]float64) bool {
	for _, name := range damageElements {
		if _, ok := s["base."+strings.ToLower(name)+".min"]; ok {
			return true
		}
	}
	return false
}

func applyGains(r *calculation.Result) {
	g := damageGains(r.Modifiers)
	g["Chaos"] += r.Stats["QualityGainChaos"]
	physical, lightning, cold, total := gainBases(r)
	for _, name := range damageElements {
		lo := g.extra(name, total.Min, physical.Min, lightning.Min, cold.Min)
		hi := g.extra(name, total.Max, physical.Max, lightning.Max, cold.Max)
		if hi > 0 {
			addRange(r, strings.ToLower(name), weaponStats{Min: lo, Max: hi}, 1, "gain."+name)
		}
	}
	if g["Lightning"] > 0 {
		r.Stats["ExtraLightningPct"] = g["Lightning"]
	}
	if lightning.Max > 0 && g["LightningAsCold"] > 0 {
		r.Stats["LightningAsColdPct"] = g["LightningAsCold"]
	}
}

func gainBases(r *calculation.Result) (physical, lightning, cold, total weaponStats) {
	for _, name := range damageElements {
		scope := modifier.Scope{strings.ToLower(name): true}
		base := weaponStats{Min: r.Modifiers.Resolve("DamageMin", scope).Base, Max: r.Modifiers.Resolve("DamageMax", scope).Base}
		if name == "Physical" {
			physical = base
		}
		if name == "Cold" {
			cold = base
		}
		if name == "Lightning" {
			lightning = base
		}
		total.Min += base.Min
		total.Max += base.Max
	}
	return
}

// У каждой части свои модификаторы конечного типа урона. Исходные свойства
// остаются неизменными для повторного расчёта другой руки и срабатываний.
func combinedHit(r *calculation.Result, kind, element string) (*native.Damage, error) {
	local := *r
	local.Modifiers = slices.Clone(r.Modifiers)
	applyGains(&local)
	main, err := rollHit(&local, kind, element)
	if err != nil {
		return nil, err
	}
	r.Stats[damageMetric(element)] = main.Average
	for _, name := range damageElements {
		part := strings.ToLower(name)
		if part == element || !local.Modifiers.Resolve("DamageMin", modifier.Scope{part: true}).Known {
			continue
		}
		hit, err := rollHit(&local, kind, part)
		if err != nil {
			return nil, err
		}
		r.Stats[damageMetric(part)] = hit.Average
		main.Average += hit.Average
	}
	main.DPS = main.Average * main.Rate
	return main, nil
}
