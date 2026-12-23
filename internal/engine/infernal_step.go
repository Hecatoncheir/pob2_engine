package engine

import (
	"math"
	"regexp"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	infernalStepAction = "InfernalStepPlayer"
	oroBase            = "Metadata/Items/Weapons/TwoHandWeapons/TwoHandSwords/FourTwoHandSword12"
	// Предел и время сброса эффекта из KeywordPopups клиента 27615557.
	sacrificialFlameLimit  = 3
	sacrificialFlameLinger = 12
)

var oroFirePerFlame = regexp.MustCompile(`^(?:gain ([0-9]+)% of damage as extra fire damage per sacrificial flame|наносит ([0-9]+)% от урона в виде дополнительного урона от огня за каждое жертвенное пламя)$`)

func oroItemLine(r *calculation.Result, e equipment, line, source string) bool {
	if !e.isNamedUnique(oroBase, "Oro's Sacrifice", "Жертва Оро") {
		return false
	}
	parts := oroFirePerFlame.FindStringSubmatch(trimImplicit(strings.ToLower(line)))
	if parts == nil {
		return false
	}
	amount, ok := parseNumber(parts[1] + parts[2])
	if ok {
		r.Modifiers.Add("FireGainPerSacrificialFlame", modifier.Base, amount, source)
	}
	return ok
}

func infernalStepStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	before := math.Floor(max(0, configured(m, "sacrificialFlames", 0)))
	after := min(before+1, sacrificialFlameLimit)
	const damage = "damage_+%_final_per_sacrificial_flame_stack"
	more := (p.Value(g.Level, damage) + a.QualityBonus(g.Quality, damage)) * after
	r.Modifiers.Add("Damage", modifier.More, more, source)
	gain := r.Modifiers.Resolve("FireGainPerSacrificialFlame", nil).Base * after
	r.Modifiers.Add("GainFire", modifier.Base, gain, source)
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["InfernalStepFlames"] = after
	s["InfernalStepFlameLingerSeconds"] = sacrificialFlameLinger
	s["InfernalStepStrikes"] = p.Stats["passions_rebuke_base_flicker_count"] + after*p.Stats["passions_rebuke_extra_flickers_per_sacrificial_flame_stack"]
	s["InfernalStepSelfFireDamage"] = after * p.Value(g.Level, "take_x_fire_damage_per_sacrificial_flame_stack_on_skill_use")
	s["InfernalStepRepeatSpeedMorePct"] = p.Value(g.Level, "flicker_strike_repeat_attack_speed_+%_final")
	warn(r, source, "Показаны средний удар, число ударов и сырой самоурон одного применения с новым Жертвенным пламенем. Выбор целей, время серии и самоурон после защит пока не моделируются.")
}
