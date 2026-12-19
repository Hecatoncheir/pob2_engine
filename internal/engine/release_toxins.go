package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const releaseToxinsAction = "ReleaseToxinsPlayer"

func hasTrapCloud(id string) bool { return id == "PoisonTrapPlayer" || id == releaseToxinsAction }

func toxinTrapBase(id string) bool {
	const base = "Metadata/Items/Weapons/TwoHandWeapons/Traps/FourTrap4"
	return id == base || id == base+"Endgame"
}

func toxinCloudStats(r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	const radius = "active_skill_base_area_of_effect_radius"
	p := a.Parts[0]
	s := r.Stats
	s["BaseSkillRadius"] = p.Value(g.Level, radius)
	s["QualityRadius"] = a.QualityBonus(g.Quality, radius)
	base := s["BaseSkillRadius"] + s["QualityRadius"]
	duration := r.Modifiers.Resolve("SkillDuration", nil).Apply(p.Value(g.Level, "base_skill_effect_duration")/1000, modifier.Exact)
	growth := p.Value(g.Level, "active_skill_ground_effect_radius_+%_final_per_second")
	cap := p.Value(g.Level, "active_skill_ground_effect_radius_+%_final_per_second_max")
	s["ToxinsCloudBaseRadius"] = base
	s["ToxinsCloudMaxRadius"] = base * (1 + min(growth*duration, cap)/100)
	warn(r, source, "Облако создаётся перед срабатыванием ловушки активного набора. Радиус роста показан для полной длительности. Положение облака, касание горящей земли после создания и выдача из другого набора требуют проверки.")
}

func (p *rotationPlan) keepReleaseToxins(r *calculation.Result, g *damageGroup) {
	if p.fight.hazards.toxins == nil {
		p.fight.hazards.toxins = g
		if p.fight.hazards.toxinsOnBurningGround {
			assumption(r, "hazard.toxins", "Облако взрывается сразу, если место его создания явно задано на горящей земле.")
		}
		return
	}
	warn(r, "hazard.toxins", "Для «Высвобождения токсинов» используется первая включённая группа.")
}

func (f *fight) releaseToxins(g *damageGroup, h linkedHit) {
	if g == nil || !g.spendUse(f) {
		return
	}
	g.uses++
	f.createCloud(g, h, 1)
	if f.hazards.toxinsOnBurningGround {
		p := f.poison
		last := len(p.clouds) - 1
		cloud := p.clouds[last]
		p.clouds = p.clouds[:last]
		f.explodeCloud(cloud)
	}
}
