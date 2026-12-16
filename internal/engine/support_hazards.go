package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// На одной цели применяется сильнейшая действующая восприимчивость.
// Сначала разрешаем текущее попадание, затем открываем окно для следующих.
type supportExposure struct {
	windows []burnWindow
	element string
}

func (e *supportExposure) add(now, ms, chance float64, element string) {
	if ms <= 0 || chance <= 0 {
		return
	}
	e.element = element
	e.windows = append(e.windows, burnWindow{now + ms/1000, min(1, chance)})
}
func (e *supportExposure) apply(now float64, d native.SkillDamage) native.SkillDamage {
	if len(e.windows) == 0 {
		return d
	}
	left := e.windows[:0]
	none := 1.
	for _, w := range e.windows {
		if w.expires > now+timeEpsilon {
			left = append(left, w)
			none *= 1 - w.chance
		}
	}
	e.windows = left
	if none == 1 {
		return d
	}
	strength := d.Mods.Resolve("ExposureEffect", nil).Apply(30, modifier.Exact)
	delta := max(0, strength-d.Target.ExposurePct) * (1 - none)
	if delta > 0 {
		resist := make(map[string]float64, 4)
		maps.Copy(resist, d.Target.Resist)
		resist[e.element] -= delta
		d.Target.Resist = resist
	}
	return d
}

func (f *fight) applyElementalExposure(d native.SkillDamage) native.SkillDamage {
	d = f.fireExposure(d)
	d = f.coldExposure.apply(f.now, d)
	return f.hazards.electric.jolt.apply(f.lightningExposure.apply(f.now, d))
}
func (f *fight) openExposure(g *damageGroup, prior float64, frozen bool) {
	if ms := g.bonus("ExposureAllMS"); ms > 0 && g.damage.ExpectedHits() > 0 {
		f.coldExposure.add(f.now, ms, 1, "Cold")
		f.lightningExposure.add(f.now, ms, 1, "Lightning")
		f.hazards.exposures = append(f.hazards.exposures, burnWindow{f.now + ms/1000, 1})
	}
	if frozen {
		f.coldExposure.add(f.now, g.bonus("ExposureFreezeMS"), 1, "Cold")
	}
	if ms := g.bonus("ExposureShockMS"); ms > 0 {
		chance := g.damage.Events(prior).Shock
		f.lightningExposure.add(f.now, ms, chance, "Lightning")
	}
	if g.link == nil && g.bonus("ExposureOnIgniteMS") > 0 {
		chance, duration := g.damage.IgniteWindow(prior)
		if duration > 0 && chance > 0 {
			f.hazards.exposures = append(f.hazards.exposures, burnWindow{f.now + g.bonus("ExposureOnIgniteMS")/1000, chance})
		}
	}
}

func (f *fight) placeGrenade(g *damageGroup, grenade pendingGrenade) {
	if limit := int(g.bonus("ManualGrenadeLimit")); limit > 0 {
		grenade.at = math.Inf(1)
		count := 0
		for i := len(f.grenades) - 1; i >= 0; i-- {
			if f.grenades[i].group != g {
				continue
			}
			count++
			if count >= limit {
				f.grenades = append(f.grenades[:i], f.grenades[i+1:]...)
				break
			}
		}
	}
	f.grenades = append(f.grenades, grenade)
}

func (p *rotationPlan) prepareManualTraps() {
	if p.fight.hazards.detonated {
		return
	}
	for _, g := range p.manual {
		if g.bonus("CanDetonate") > 0 && g.link != nil {
			for _, other := range p.manual {
				if other.link == nil && clientmeta.HasTag(other.id, "Detonator") {
					other.detonator = true
				}
			}
			return
		}
	}
}

var hazardOps = map[string]supportOp{
	"inflict_exposure_for_x_ms_on_ignite":                                         flat("ExposureOnIgniteMS"),
	"inflict_exposure_for_x_ms_on_shock":                                          flat("ExposureShockMS"),
	"support_apply_exposure_for_X_ms_on_freeze":                                   flat("ExposureFreezeMS"),
	"hazards_cant_trigger_x_seconds_after_creation":                               flat("HazardArmSeconds"),
	"support_chain_reaction_damage_+%_final":                                      more("Damage.trap"),
	"support_chain_reaction_damage_+%_final_per_trap_in_stealth_trigger_sequence": flat("AmbushStep"),
	"support_delayed_reaction_base_hazard_duration_override":                      flat("DelayTrapMS"),
	"support_sunblast_hazard_hazard_damage_+%_final":                              more("Damage.hazard"),
	"hazards_trigger_at_end_of_duration_instead":                                  flat("ExpiryTrap"),
	"support_planned_trap_cannot_be_triggered_by_enemies":                         flat("DetonatorOnly"),
	"hazard_can_be_detonated_by_detonator_skills":                                 flat("CanDetonate"),
	"support_trap_damage_+%_final":                                                more("Damage.trap"),
	"base_grenade_limit":                                                          flat("ManualGrenadeLimit"),
	"grenade_only_detonate_from_detonators":                                       flat("DetonatorOnly"),
	"support_long_fuse_detonation_damage_+%_final":                                more("Damage"),
}
