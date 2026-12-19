package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	consecrateAction    = "StaffConsecratePlayer"
	sanctifiedStaffBase = "Metadata/Items/Weapons/TwoHandWeapons/Staves/FourStaff12"
	// Базовые свойства освящённой земли из KeywordPopups клиента 27491293.
	consecrateLifeRegen   = 5
	consecrateReduceCurse = 50
)

func (c *Calculator) applyConsecrate(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	main := c.held(m, "Weapon 1")
	if main.unverified || main.definition.ID != sanctifiedStaffBase {
		diagnostic(r, "missing", source, "Для «Освящения» нужен Освящённый посох в активном наборе.")
		return
	}
	p := a.Parts[0]
	mods := append(utilityModifiers(r), local...)
	setConsecrateStats(r, mods, g, a, p)
	if m.Config["onConsecratedGround"].Value != "true" {
		return
	}
	s := r.Stats
	effect := s["ConsecrateEffectPct"] / 100
	s["ConsecrateLifeRegenPct"] = consecrateLifeRegen + consecrateLifeRegen*effect
	s["ConsecrateCurseReductionPct"] = consecrateReduceCurse + consecrateReduceCurse*effect
	r.Modifiers.Add("LifeRegenPct", modifier.Base, s["ConsecrateLifeRegenPct"], source)
	r.Modifiers.Add("CurseEffectOnSelf", modifier.Increase, -s["ConsecrateCurseReductionPct"], source)
	assumption(r, source, "Восстановление и ослабление проклятий показаны в момент, когда герой стоит на освящённой земле.")
}

func setConsecrateStats(r *calculation.Result, mods modifier.List, g build.Gem, a clientmeta.Action, p clientmeta.Part) {
	s := r.Stats
	area := mods.Resolve("SkillArea", nil)
	area.Increased += mods.Resolve("SpellArea", nil).Increased
	radius := p.Value(g.Level, "active_skill_base_area_of_effect_radius") / 10
	s["ConsecrateRadiusMetres"] = radius * math.Sqrt(max(0, area.Apply(1, modifier.Exact)))
	duration := p.Value(g.Level, "base_skill_effect_duration") / 1000
	duration = mods.Resolve("SkillDuration", nil).Apply(duration, modifier.Exact)
	s["ConsecrateDurationSeconds"] = mods.Resolve("SupportGroundDuration", nil).Apply(duration, modifier.Exact)
	s["ConsecrateEffectPct"] = p.Value(g.Level, "consecrated_ground_effect_+%")
	speed := mods.Resolve("Speed", modifier.Scope{"spell": true})
	speed.Increased += a.QualityBonus(g.Quality, "base_cast_speed_+%")
	if rate := speed.Apply(1, modifier.Exact); rate > 0 {
		s["ConsecrateCastSeconds"] = a.Timing(g.Level).Cast / rate
	}
}

func consecrateSupport(mods *modifier.List, p clientmeta.Part, source string) bool {
	if pureSkillAreaSupport(mods, p, source) {
		return true
	}
	const groundDuration = "ground_effect_duration_+%"
	if v, ok := p.Stats[groundDuration]; ok && len(p.Stats) == 1 && len(p.Flags)+len(p.Values)+len(p.Base) == 0 {
		mods.Add("SupportGroundDuration", modifier.Increase, v, source)
		return true
	}
	return false
}
