package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const trapConduitAction = "TrapConduitBeamPlayer"

func conduitTrapBase(id string) bool {
	const base = "Metadata/Items/Weapons/TwoHandWeapons/Traps/FourTrap8"
	return id == base || id == base+"Endgame"
}

func trapConduitStats(r *calculation.Result, g build.Gem, a clientmeta.Action, source string) {
	p := a.Parts[0]
	radius := p.Value(g.Level, "active_skill_base_area_of_effect_radius")
	r.Stats["BaseSkillRadius"] = radius
	r.Stats["ConduitTargetRadius"] = radius
	const chains = "number_of_chains"
	r.Stats["ConduitChains"] = max(0, math.Floor(p.Value(g.Level, chains)+
		a.QualityBonus(g.Quality, chains)+r.Stats["AdditionalChains"]))
	warn(r, source, "Разряд запускается после ловушки активного набора. Основная цель проверяется по радиусу от ловушки. Переходы по соседним врагам, время полёта и запуск из другого набора пока не моделируются.")
}

func (p *rotationPlan) keepTrapConduit(r *calculation.Result, g *damageGroup) {
	if p.fight.hazards.conduit == nil {
		p.fight.hazards.conduit = g
		return
	}
	warn(r, "hazard.conduit", "Для «Проводника» используется первая включённая группа.")
}

func (f *fight) releaseTrapConduit(g *damageGroup) {
	if g == nil {
		return
	}
	s := g.damage.Stats
	if s["ConduitTargetDistance"] > s["SkillRadius"]/10+timeEpsilon || !g.spendUse(f) {
		return
	}
	g.uses++
	f.linkedStrike(g, f.hitState(g), 0, 1)
}
