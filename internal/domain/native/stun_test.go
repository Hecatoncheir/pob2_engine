package native

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestStunFromHits(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100, "CritChance": 50, "CritBonus": 100}}
	d.Mods.Add("StunBuildup", modifier.Increase, 15, "test")
	d.Mods.Add("CritStunBuildup", modifier.More, 30, "test")
	// Половина попаданий критические с двойным уроном, на них приходится две трети урона.
	if got := d.HeavyStun(100, true, false); math.Abs(got-100*1.5*1.5*1.15*1.2) > 1e-8 {
		t.Fatal(got)
	}
	d.Stats["ColdAverage"] = 100
	if got := d.HeavyStun(100, false, true); math.Abs(got-100*1.25*1.15*1.2) > 1e-8 {
		t.Fatal(got)
	}
	if d.HeavyStun(0, true, false) != 0 {
		t.Fatal("Нет попаданий")
	}
}
