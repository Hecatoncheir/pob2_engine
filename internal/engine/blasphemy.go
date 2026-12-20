package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const blasphemyAction = "BlasphemyPlayer"

func applyBlasphemy(m build.Model, r *calculation.Result, gems []build.Gem, index int, p clientmeta.Part) {
	base := gems[0]
	source := gemSource(index, 1, base)
	penalty := p.Value(base.Level, "support_blasphemy_curse_effect_+%_final")
	radius := p.Value(base.Level, "active_skill_base_area_of_effect_radius") / 10
	if radius <= 0 || penalty >= 0 {
		warn(r, source, "Неизвестны радиус или сила ауры проклятия.")
		return
	}
	mods := utilityModifiers(r)
	area := mods.Resolve("SkillArea", nil)
	area.Increased += mods.Resolve("AuraArea", nil).Increased
	radius *= math.Sqrt(max(0, area.Apply(1, modifier.Exact)))
	r.Stats["BlasphemyRadiusMetres"] = radius
	inRange := configured(m, "enemyDistance", 0) <= radius
	var local modifier.List
	local.Add("CurseEffect", modifier.More, penalty, source)
	linked := 0
	for j, gem := range gems[1:] {
		if !gem.Enabled {
			continue
		}
		path := gemSource(index, j+2, gem)
		curse, ok := utilityAction(gem.ID)
		if !ok || !knownCurse(curse.Root) {
			warn(r, path, "В этой ауре поддерживаются только вложенные проклятия с известным эффектом.")
			continue
		}
		linked++
		if inRange {
			applyCurseAura(m, r, gem, curse.Root, local, path)
		}
	}
	if linked == 0 {
		diagnostic(r, "missing", source, "Добавьте проклятие в группу «Богохульства».")
	}
}

func applyCurseAura(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, local modifier.List, source string) {
	g.Level = equippedSpellLevel(g, r.Modifiers)
	if !activeCurse(m, r, a.Parts[0], g.Level, source) {
		return
	}
	amount, effect, mods := curseEffect(r, g, a, local, source)
	if mods == nil {
		return
	}
	r.Stats[a.ID+"Magnitude"] = amount
	activateCurse(m, r, g, a, source, amount, effect)
}
