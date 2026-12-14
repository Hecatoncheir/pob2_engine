package native

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"testing"
)

func TestFrozenHitResistance(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"FrozenTarget": 1}, Target: Target{Resist: map[string]float64{"Cold": 30, "Chaos": 20, "Fire": -10}}}
	d.Mods.Add("InvertFrozen", modifier.Base, 1, "item")
	if d.mitigation("Cold", true) != 1.3 || d.mitigation("Fire", true) != 0.9 || d.mitigation("Chaos", true) != 0.8 || d.mitigation("Cold", false) != 0.7 {
		t.Fatal("обращение относится лишь к попаданиям стихиями")
	}
}
