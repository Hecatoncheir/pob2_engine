package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"testing"
)

func TestFrostSupportRanks(t *testing.T) {
	for rank := 1; rank <= 3; rank++ {
		r := frostRank(t, rank)
		d := native.SkillDamage{Stats: r.Stats}
		d.Stats["AverageDamage"] = 10
		d.Stats["HitChance"] = 100
		meter := frostMeter{threshold: 1e6}
		countToFirstFreeze(&meter, d)
		meter.report(r.Stats, 20)
		checkValues(t, r, map[string]float64{"ChanceFreezeCount": 1, "FreezeCount": 1})
		if rank == 1 {
			if meter.spread != 0 {
				t.Fatal(meter.spread)
			}
		} else {
			checkValues(t, r, map[string]float64{"NearbyChillApplications": 2, "NearbyChillActiveSeconds": 8})
		}
	}
}
func frostRank(t *testing.T, rank int) calculation.Result {
	t.Helper()
	r := calculation.Result{Stats: map[string]float64{"EffectiveGemLevel": 20}}
	a := supportAction{r: &r, m: build.Model{Config: map[string]build.ConfigValue{
		"nearbyEnemies": {Value: "2"}, "frostSpreadDistance": {Value: "3"},
	}}}
	for _, name := range []string{"ChanceToFreeze", "SpreadingFrost"} {
		if !a.apply("Metadata/Items/Gems/SupportGem"+name, rank) {
			t.Fatal(name, rank)
		}
	}
	checkValues(t, r, map[string]float64{"DirectFreezeChancePct": float64(5 + rank*5), "FrostSpreadRadiusMetres": float64(rank + 1)})
	return r
}

func TestMarkReactivationAndGround(t *testing.T) {
	s := map[string]float64{"FreezingMarkSeconds": 8, "FreezingMarkBuffSeconds": 10, "FreezingMarkColdPct": 30, "EternalMark": 1, "ChargedMarkMS": 6000}
	f := fight{seconds: 20}
	f.frost.mark = newFreezingMark(s, 0)
	mark := &f.frost.mark
	mark.consume(1)
	if !mark.active(2) || mark.cold(2) != 30 {
		t.Fatal(mark)
	}
	mark.consume(5)
	mark.consume(7)
	if mark.active(6) || mark.cold(12) != 30 || mark.cold(15) != 0 {
		t.Fatal(mark)
	}
	f.chargedGround(19)
	f.gains.report(s)
	mark.report(s, 20)
	checkValues(t, calculation.Result{Stats: s}, map[string]float64{"FreezingMarkActivations": 2, "FreezingMarkConsumedAt": 5, "FreezingMarkBuffUptimePct": 70, "ShockedGroundActiveSeconds": 10})
}

func countToFirstFreeze(meter *frostMeter, d native.SkillDamage) {
	for i := range 10 {
		if meter.hit(d, float64(i), 20) {
			return
		}
	}
}
