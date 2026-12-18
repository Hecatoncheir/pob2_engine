package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func canCascade(g *damageGroup) bool {
	return !g.minion && !g.automatic && clientmeta.IsSpell(g.id) && clientmeta.HasTag(g.id, "Cascadable")
}
func (p *rotationPlan) prepareCascades(m build.Model, r *calculation.Result) {
	caster, offering := false, false
	for _, g := range p.manual {
		caster = caster || canCascade(g)
		if g.rite != nil && g.bonus("OfferingCascade") > 0 {
			offering = true
		}
	}
	if !offering {
		return
	}
	if !caster {
		missing(r, "offering.cascade", "Для повтора у шипа добавьте чары, допускающие каскад.")
	}
	if m.Config["offeringOverlaps"].Value == "" {
		missing(r, "offeringOverlaps", "Укажите число шипов, у которых область повторных чар задевает цель. По умолчанию дополнительных попаданий нет.")
	}
}
func (f *fight) cascadeOfferings(g *damageGroup, factor float64) {
	o := &f.gems.offers
	if len(o.windows) == 0 || !canCascade(g) {
		return
	}
	left := o.overlap
	for _, w := range o.windows {
		if f.now >= w.end || w.owner.bonus("OfferingCascade") == 0 {
			continue
		}
		f.gems.add("OfferingCascades", 1)
		if left > 0 {
			left--
			f.gems.add("OfferingCascadeHits", 1)
			f.extraStrike(g, factor*(1+w.owner.bonus("OfferingCascadeMore")/100))
		}
	}
}
