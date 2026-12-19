package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	galvanicFieldGem    = "Metadata/Items/Gems/SkillGemGalvanicField"
	galvanicFieldAction = "GalvanicFieldBuffPlayer"
	galvanicWandBase    = "Metadata/Items/Weapons/OneHandWeapons/Wands/FourWand6"
)

func (c *Calculator) addGalvanicField(m build.Model, r *calculation.Result, g build.Gem, source string) string {
	main := c.held(m, "Weapon 1")
	if main.unverified || main.definition.ID != galvanicWandBase {
		diagnostic(r, "missing", source, "Для «Электризующего поля» нужен жезл с этим умением в активном наборе.")
		return ""
	}
	a := clientmeta.Actions(g.ID)[0].Root
	orb := a.Parts[1]
	setGalvanicStats(r, g, a)
	if g.StatSet != 2 {
		warn(r, source, "Показан бонус шанса шока до создания сферы. Первое наложение шока, которое тратит этот бонус, пока не моделируется.")
		return ""
	}
	if m.Config["galvanicFieldAttached"].Value != "true" {
		missing(r, "galvanicFieldAttached", "Для оценки удара сферы укажите, что она уже прикреплена к цели после наложения шока.")
		return ""
	}
	damage := clientmeta.Variants(g.ID)[g.StatSet].Damage[g.Level]
	if len(damage) != 3 {
		warn(r, source, "Для сферы нет диапазона урона этого уровня.")
		return ""
	}
	addCritical(r, orb.Critical[g.Level]/100, source)
	if orb.Has("never_shock") {
		r.Modifiers.Add("CannotShock", modifier.Base, 1, source)
	}
	r.Modifiers.Add("Seconds", modifier.Base, r.Stats["GalvanicBoltSeconds"], source)
	r.Stats["AverageHitOnly"] = 1
	warn(r, source, "Показан один разряд прикреплённой сферы. Последующие разряды, переходы между целями и замена сферы пока не включены в ротацию.")
	return addGemDamage(r, damage, source)
}

func setGalvanicStats(r *calculation.Result, g build.Gem, a clientmeta.Action) {
	buff, orb := a.Parts[0], a.Parts[1]
	s := r.Stats
	s["GalvanicBuffShockMorePct"] = buff.Value(g.Level, "galvanic_field_shock_chance_+%_final")
	s["GalvanicOrbLimit"] = orb.Value(g.Level, "galvanic_field_maximum_number_of_spheres")
	s["GalvanicBoltSeconds"] = orb.Value(g.Level, "base_galvanic_field_beam_delay_ms") / 1000
	s["GalvanicOrbChains"] = orb.Value(g.Level, "number_of_chains") + math.Floor(a.QualityBonus(g.Quality, "number_of_chains"))
}
