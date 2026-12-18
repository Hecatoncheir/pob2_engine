package engine

import (
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type impaleEvents struct {
	extraLimit                                                                  int
	spectral, explosion, poison, peak, last, immuneUntil, activeUntil, triggers float64
	recent                                                                      []float64
	bonus                                                                       remainder
	stored                                                                      []float64
	poisonUntil, applied, extracted, extra, eruption, fragments                 float64
}

// Самый сильный прокол извлекается первым. При заполнении запаса
// остаются самые сильные эффекты.
func (v *impaleEvents) add(amount float64, count int) {
	if amount <= 0 {
		return
	}
	for range count {
		v.stored = append(v.stored, amount)
	}
	slices.Sort(v.stored)
	if n := len(v.stored) - clientmeta.Hazards().ImpaleLimit - v.extraLimit; n > 0 {
		v.stored = v.stored[n:]
	}
	v.applied += float64(count)
}

func (v *impaleEvents) take(now float64, limit int) (float64, int) {
	n := min(limit, len(v.stored))
	first := len(v.stored) - n
	damage := 0.0
	for _, amount := range v.stored[first:] {
		damage += amount
	}
	v.stored = v.stored[:first]
	v.extracted += float64(n)
	v.extra += damage
	eruption := 0.0
	if now < v.poisonUntil {
		eruption = damage * clientmeta.Hazards().ImpalePoisonPct / 100
		v.eruption += eruption
	}
	return damage + eruption, n
}

func (f *fight) impale(g *damageGroup, d *native.SkillDamage, p clientmeta.Part, h linkedHit) {
	if d.Stats["HitChance"] <= 0 {
		return
	}
	v := &f.hazards.impales
	level := int(g.damage.Stats["LinkedLevel"])
	if count := int(p.Value(level, "inflict_impale_X_times_on_hit") + g.bonus("SupportImpales")); count > 0 {
		scale := 1 + (p.Value(level, "active_skill_impale_magnitude_+%_final")+g.damage.Stats["ClusterQuality"])/100
		v.extraLimit = int(g.bonus("MaxImpales"))
		magnitude := d.Mods.Resolve("ImpaleMagnitude", nil)
		if clientmeta.IsSpell(g.id) {
			magnitude.Increased += d.Mods.Resolve("SpellImpaleMagnitude", nil).Increased
		}
		scale = magnitude.Apply(scale, modifier.Exact)
		f.darkImpales(d.Stats["PhysicalAverage"], count)
		v.add(d.Stats["PhysicalAverage"]*clientmeta.Hazards().ImpalePct/100*scale, count)
		return
	}
	f.extractImpales(g, d, p, h)
}
func (f *fight) extractImpales(g *damageGroup, d *native.SkillDamage, p clientmeta.Part, h linkedHit) {
	v := &f.hazards.impales
	limit := 1 + int(p.Stats["extract_up_to_X_additional_impale_stacks_on_hit"])
	if len(v.stored) > 0 {
		limit += int(v.bonus.take(g.bonus("ExtraImpaleChance") / 100))
	}
	damage, count := v.take(f.now, limit)
	f.reduceImpaledRegen(g, count)
	// Не применяем к извлечённому урону повторно конверсию, крит и усиления.
	if g.bonus("BlackVenom") > 0 {
		v.extractSpectral(f.now, d, damage, g.bonus("SpectralImpalePct"))
	} else {
		d.AddFixedPhysical(damage)
	}
	if count > 0 && p.ID == "FreezingTrapPlayer" {
		f.scheduleIce(g, h, count)
	}
	if p.Has("global_poison_on_hit") && d.Stats["PhysicalAverage"]+d.Stats["ChaosAverage"] > 0 {
		v.poisonUntil = f.now + clientmeta.Ailments().PoisonSeconds
	}
	if p.Has("global_maim_on_hit") {
		f.hazards.darts.onHit(f)
	}
}

func (f *fight) reduceImpaledRegen(g *damageGroup, count int) {
	v := &f.hazards.impales
	if per := g.bonus("RegenReductionPerImpale"); per > 0 && count > 0 {
		for len(v.recent) > 0 && v.recent[0] <= f.now-8 {
			v.recent = v.recent[1:]
		}
		for range count {
			v.recent = append(v.recent, f.now)
		}
		reduction := min(100, per*float64(len(v.recent)))
		g.damage.Stats["PeakEnemyRegenReduction"] = max(g.damage.Stats["PeakEnemyRegenReduction"], reduction)
	}
}

// Взрыв наносит 60% хранимого урона также основной цели. По данным
// KeywordPopups только урон по области накапливает нейротоксин.
func (v *impaleEvents) extractSpectral(now float64, d *native.SkillDamage, damage, pct float64) {
	if now < v.activeUntil {
		d.Stats["ChaosAverage"] *= 1.2
	}
	if damage <= 0 {
		return
	}
	blast := damage * pct / 100
	v.spectral += damage
	v.explosion += blast
	total := damage + blast
	if now < v.activeUntil {
		total *= 1.2
	}
	d.Stats["ChaosAverage"] += total
	d.Stats["AverageDamage"] += total
	if now < v.immuneUntil || d.Target.Threshold <= 0 || !d.Mods.Resolve("Neurotoxin", nil).Known {
		return
	}
	if now-v.last >= 8 {
		v.poison = 0
	}
	v.last = now
	v.poison = min(100, v.poison+blast*max(0, 1-d.Target.Resist["Chaos"]/100)*20/d.Target.Threshold)
	v.peak = max(v.peak, v.poison)
	if v.poison >= 100 {
		v.triggers++
		v.poison = 0
		v.activeUntil = now + 5
		v.immuneUntil = v.activeUntil + 12
	}
}

func (f *fight) scheduleIce(g *damageGroup, h linkedHit, count int) {
	for _, a := range clientmeta.Actions(g.id)[0].Linked {
		if a.ID != "IceFragmentsFreezingTrapPlayer" || len(a.Parts) == 0 {
			continue
		}
		stats := a.Parts[0].Stats
		at := f.now + stats["base_skill_detonation_time"]/1000
		if at > f.seconds+1e-9 || at <= f.now {
			return
		}
		for range count * int(stats["base_number_of_projectiles"]) {
			f.hazards.delayed = append(f.hazards.delayed, delayedAction{at: at, group: g, hit: h, weight: 1, fragment: &a})
		}
		f.sortDelayed()
		return
	}
}

func (v *impaleEvents) report(s map[string]float64) {
	if v.applied == 0 {
		return
	}
	s["ImpalesApplied"] = v.applied
	s["ImpalesExtracted"] = v.extracted
	s["ImpaleExtraPhysical"] = max(0, v.extra-v.spectral)
	if v.spectral > 0 {
		s["ImpaleExtraChaos"] = v.spectral
		s["SpectralExplosionChaos"] = v.explosion
		s["NeurotoxinPeakPct"] = v.peak
		s["NeurotoxinTriggers"] = v.triggers
	}
	s["ImpalePoisonEruption"] = v.eruption
	s["IceFragmentHits"] = v.fragments
}
