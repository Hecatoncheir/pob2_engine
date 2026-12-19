package engine

import (
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const elementalSiphonAction = "ElementalSiphonPlayer"

type siphonResistance map[string]float64

func strongestPositiveResistance(resist map[string]float64) (string, bool) {
	best, tied := "", false
	for _, element := range [...]string{"Fire", "Cold", "Lightning"} {
		n := resist[element]
		if n <= 0 {
			continue
		}
		if n > resist[best] {
			best, tied = element, false
		} else if n == resist[best] {
			tied = true
		}
	}
	return best, tied
}

func (v siphonResistance) apply(d native.SkillDamage, now float64) (native.SkillDamage, bool) {
	var resist map[string]float64
	for element, end := range v {
		if end <= now || d.Target.Resist[element] <= 0 {
			continue
		}
		if resist == nil {
			resist = maps.Clone(d.Target.Resist)
		}
		resist[element] = 0
	}
	if resist == nil {
		return d, false
	}
	d.Target.Resist = resist
	return d, true
}

func elementalSiphonStats(r *calculation.Result, g build.Gem, source string) {
	p := clientmeta.Actions(g.ID)[0].Root.Parts[0]
	r.Stats["DashRangeMetres"] = p.Value(g.Level, "base_melee_dash_range") / 10
	warn(r, source, "После попадания учитывается одно строго наибольшее положительное сопротивление. Равные сопротивления, всплески, поглощение состояний и дальность рывка ещё не рассчитаны.")
}

func (f *fight) elementalSiphonStrike(g *damageGroup, factor float64) {
	current, _ := f.siphonedResistances.apply(g.damage, f.now)
	element, tied := strongestPositiveResistance(current.Target.Resist)
	landed := g.series.siphonLanded.take(min(1, g.damage.ExpectedHits())) > 0
	f.strikeOnce(g, factor)
	switch {
	case !landed || element == "":
		if g.reserve == nil {
			g.ready = f.now
			f.gems.add("SiphonResistCooldownResets", 1)
		}
	case tied:
		f.gems.add("SiphonAmbiguousResistance", 1)
	default:
		f.applySiphonResistance(g, element)
	}
}

func (f *fight) applySiphonResistance(g *damageGroup, element string) {
	duration := g.damage.Stats["SkillEffectSeconds"]
	if duration <= 0 {
		return
	}
	if f.siphonedResistances == nil {
		f.siphonedResistances = make(siphonResistance, 3)
	}
	f.siphonedResistances[element] = f.now + duration
	f.gems.add("Siphon"+element+"ResistanceRemoved", 1)
}
