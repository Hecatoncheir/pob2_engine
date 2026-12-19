package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const brinerotID = "Metadata/Items/Gems/SkillGemBrinerotConduit"

func (c *Calculator) describeBrinerot(m build.Model, r *calculation.Result, g build.Gem, source string) {
	if g.ID != brinerotID {
		return
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return
	}
	a := chains[0].Root
	const key = "brinerot_conduit_maximum_durability"
	r.Stats["BrinerotDurability"] = math.Floor(a.Parts[0].Value(g.Level, key) + a.QualityBonus(g.Quality, key))
	main, off := c.held(m, "Weapon 1"), c.held(m, "Weapon 2")
	if martialWeapon(main) || martialWeapon(off) {
		return
	}
	if main.name == "" && off.name == "" {
		diagnostic(r, "missing", source, "Для проводника требуется воинское оружие в активном наборе.")
		return
	}
	warn(r, source, "Для проводника требуется подходящее воинское оружие в активном наборе.")
}

func martialWeapon(w equipment) bool {
	if w.weapon == nil || w.unverified {
		return false
	}
	return isMeleeBase(w.definition.ID) || w.matchesWeapon("bow") || w.matchesWeapon("crossbow")
}
