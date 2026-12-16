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
	for _, name := range []string{"Fire", "Lightning", "Cold"} {
		g["PhysicalAs"+name] = mods.Resolve("PhysicalAsExtra"+name, nil).Base
		g[name+"AsChaos"] = mods.Resolve(name+"AsExtraChaos", nil).Base
		g["ElementalAs"+name] = mods.Resolve("ElementalAsExtra"+name, nil).Base
	}
	random := mods.Resolve("GainRandom", nil).Base / 3
	for _, name := range []string{"Cold", "Fire", "Lightning"} {
		g[name] += random
	}
	return g
}

func (g gains) extra(name string, total, physical, lightning, cold float64) float64 {
	v := total*g[name] + physical*g["PhysicalAs"+name]
	switch name {
	case "Cold":
		v += lightning * g["LightningAsCold"]
	case "Fire":
		v += cold * g["FireFromCold"]
	case "Lightning":
		v += cold * g["LightningFromCold"]
	}
	return v / 100
}

// В расчёт входят только диапазоны до прибавок. Несколько поддержек
// работают одновременно, не превращая добавленный урон в новый источник.
func (g gains) chaosFromElements(fire, cold, lightning float64) float64 {
	return (fire*g["FireAsChaos"] + cold*g["ColdAsChaos"] + lightning*g["LightningAsChaos"]) / 100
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
	fire := modifier.Scope{"fire": true}
	chaosMin := g.chaosFromElements(r.Modifiers.Resolve("DamageMin", fire).Base, cold.Min, lightning.Min)
	chaosMax := g.chaosFromElements(r.Modifiers.Resolve("DamageMax", fire).Base, cold.Max, lightning.Max)
	elemental := weaponStats{}
	if g["ElementalAsFire"]+g["ElementalAsCold"]+g["ElementalAsLightning"] > 0 {
		elemental = elementalBases(r)
	}
	coldOnly := r.Modifiers.Resolve("GainAsColdInstead", nil).Known
	for _, name := range damageElements {
		lo := g.extra(name, total.Min, physical.Min, lightning.Min, cold.Min)
		hi := g.extra(name, total.Max, physical.Max, lightning.Max, cold.Max)
		if name == "Chaos" {
			lo += chaosMin
			hi += chaosMax
		}
		lo += elemental.Min * g["ElementalAs"+name] / 100
		hi += elemental.Max * g["ElementalAs"+name] / 100
		if hi > 0 {
			target := strings.ToLower(name)
			if coldOnly {
				target = "cold"
			}
			addRange(r, target, weaponStats{Min: lo, Max: hi}, 1, "gain."+name)
		}
	}
	if g["Lightning"] > 0 {
		r.Stats["ExtraLightningPct"] = g["Lightning"]
	}
	if lightning.Max > 0 && g["LightningAsCold"] > 0 {
		r.Stats["LightningAsColdPct"] = g["LightningAsCold"]
	}
}

func elementalBases(r *calculation.Result) (v weaponStats) {
	for _, name := range []string{"cold", "lightning", "fire"} {
		scope := modifier.Scope{name: true}
		v.Min += r.Modifiers.Resolve("DamageMin", scope).Base
		v.Max += r.Modifiers.Resolve("DamageMax", scope).Base
	}
	return v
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
	lunarGain(&local)
	convertClientDamage(local.Modifiers)
	if element == "physical" && local.Modifiers.Resolve("SpectralConversion", nil).Known {
		element = "chaos"
	}
	if local.Modifiers.Resolve("AvatarOfFire", nil).Known {
		element = "fire"
	} else if element == "fire" && local.Modifiers.Resolve("FireSpellChaos", nil).Known {
		element = "chaos"
	}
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
