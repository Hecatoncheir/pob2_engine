package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	sandDiskAction   = "SandDiskPlayer"
	sandDiskDuration = "base_skill_effect_duration"
)

// У духов коэффициент задан на заклинании, которое они применяют.
var spiritQuality = map[string]struct{ key, stat string }{
	"SpiritOfNgamahuSpell":  {"active_skill_ignite_effect_+%_final", "IgniteMagnitude"},
	"SpiritsOfSoleraiSpell": {"active_skill_fire_damage_+%_final", "Damage.fire"},
}

func spiritQualityKnown(c clientmeta.Chain) bool {
	if len(c.Linked) != 1 || reactionRules[c.Root.ID].child != c.Linked[0].ID {
		return false
	}
	spell := c.Linked[0]
	rule, ok := spiritQuality[spell.ID]
	if !ok || len(spell.Quality) != 1 || spell.Quality[rule.key] == 0 {
		return false
	}
	for _, factor := range c.Root.Quality {
		if factor != 0 {
			return false
		}
	}
	return true
}

func applySpiritQuality(d *native.SkillDamage, spell clientmeta.Action, quality int) {
	rule, ok := spiritQuality[spell.ID]
	if !ok || quality == 0 {
		return
	}
	d.Mods.Add(rule.stat, modifier.More, spell.QualityBonus(quality, rule.key), spell.ID+".quality")
}
