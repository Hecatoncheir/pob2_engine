package native

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestAffinityPhysical(t *testing.T) {
	d := SkillDamage{Stats: map[string]float64{"PhysicalAverage": 100}, Target: Target{Resist: map[string]float64{"Physical": 30}}}
	d.Mods.Add("OpeningCrush", modifier.Base, 1, "test")
	d.Mods.Add("IgnorePhysicalChance", modifier.Base, 20, "test")
	if math.Abs(d.physicalHit()-88) > 1e-8 || d.Target.BreakEffects.Crushed {
		t.Fatal(d.physicalHit())
	}
}

func TestAffinityConversions(t *testing.T) {
	var mods modifier.List
	mods.Add("FireAsCold", modifier.Base, 5, "test")
	mods.Add("ColdAsLightning", modifier.Base, 5, "test")
	mods.Add("ChaosAsFire", modifier.Base, 5, "test")
	got := incoming{fire: 100, cold: 200, chaos: 300}.convert(mods)
	if got != (incoming{fire: 110, cold: 195, lightning: 10, chaos: 285}) {
		t.Fatal(got)
	}
}

func TestAffinityCriticalLuck(t *testing.T) {
	var mods modifier.List
	mods.Add("LuckyCriticalDamage", modifier.Base, 1, "test")
	if math.Abs(WeightedLuck(mods, "lightning", 50, 100)-2./3) > 1e-9 {
		t.Fatal("неверная доля критического урона")
	}
	mods.Add("LuckyLightningChance", modifier.Base, 100, "test")
	if WeightedLuck(mods, "lightning", 50, 100) != 1 {
		t.Fatal("повторная удача")
	}
}
