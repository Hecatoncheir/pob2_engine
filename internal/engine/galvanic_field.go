package engine

import (
	"math"
	"slices"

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
	if g.StatSet == 2 && m.Config["galvanicFieldAttached"].Value != "true" {
		missing(r, "galvanicFieldAttached", "Для оценки удара сферы укажите, что она уже прикреплена к цели после наложения шока.")
		return ""
	}
	damage := clientmeta.Variants(g.ID)[2].Damage[g.Level]
	if len(damage) != 3 {
		warn(r, source, "Для сферы нет диапазона урона этого уровня.")
		return ""
	}
	addCritical(r, orb.Critical[g.Level]/100, source)
	if orb.Has("never_shock") {
		r.Modifiers.Add("CannotShock", modifier.Base, 1, source)
	}
	cast := a.Timing(g.Level).Cast
	if cast <= 0 || r.Stats["GalvanicBoltSeconds"] <= 0 {
		warn(r, source, "Не задано время сотворения или период разрядов Электризующего поля.")
		return ""
	}
	r.Modifiers.Add("Seconds", modifier.Base, cast, source)
	r.Stats["CastSeconds"] = cast
	r.Stats["GalvanicSeconds"] = orb.Value(g.Level, effectTime) / 1000
	r.Stats["GalvanicNearby"] = configured(m, "nearbyEnemies", 0)
	if g.StatSet == 2 {
		r.Stats["GalvanicAttached"] = 1
	}
	assumption(r, source, "Среднее попадание относится к разряду. Усиление расходуется при первом шоке героя. Уже прикреплённая сфера начинает с полного срока. Первый разряд через один интервал, переходы по соседям не повторяют удар по основной цели.")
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

// У героя один активный эффект и одна прикреплённая сфера. Новый шок
// заменяет сферу только после повторного сотворения усиления.
type galvanicState struct {
	group      *damageGroup
	armed      bool
	generation int
	until      float64
}

func (f *fight) prepareGalvanic(g *damageGroup) {
	f.independent = true
	f.gems.track = true
	if g.damage.Stats["GalvanicAttached"] > 0 {
		g.ready = f.seconds + 1
		f.attachOrb(g)
	}
}

func (f *fight) galvanicChance(g *damageGroup) (float64, float64) {
	field := &f.fieldOrb
	if !field.armed || g.minion || g.id == galvanicFieldGem {
		return g.damage.ShockWindow()
	}
	d := g.damage
	d.Mods = slices.Clone(d.Mods)
	d.Mods.Add("ShockChance", modifier.More, field.group.damage.Stats["GalvanicBuffShockMorePct"], galvanicFieldAction)
	chance, seconds := d.ShockWindow()
	if chance > 0 {
		f.gems.add("GalvanicShockAttempts", 1)
	}
	return chance, seconds
}

func (f *fight) consumeGalvanic(g *damageGroup) {
	field := &f.fieldOrb
	if !field.armed || g.minion || g.id == galvanicFieldGem {
		return
	}
	field.armed = false
	field.group.ready = f.now
	f.attachOrb(field.group)
}

func (f *fight) attachOrb(g *damageGroup) {
	field := &f.fieldOrb
	if field.until > f.now+timeEpsilon {
		f.gems.add("GalvanicReplaced", 1)
	}
	field.generation++
	field.until = f.now + g.damage.Mods.Resolve("SkillDuration", nil).Apply(g.damage.Stats["GalvanicSeconds"], modifier.Exact)
	f.gems.add("GalvanicSpheres", 1)
	f.scheduleBolt(g, field.generation)
}

func (f *fight) scheduleBolt(g *damageGroup, generation int) {
	at := f.now + g.damage.Stats["GalvanicBoltSeconds"]
	if at > f.seconds+timeEpsilon || at >= f.fieldOrb.until-timeEpsilon {
		return
	}
	f.queueAttack(scheduledAttack{at: at, event: func(f *fight) {
		if f.fieldOrb.generation != generation {
			return
		}
		s := g.damage.Stats
		f.gems.add("GalvanicBolts", 1)
		f.gems.add("GalvanicSecondaryHits", min(s["GalvanicOrbChains"]+s["AdditionalChains"], s["GalvanicNearby"]))
		f.extraStrike(g, 1)
		f.scheduleBolt(g, generation)
	}})
}
