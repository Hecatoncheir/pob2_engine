package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestTorrentRequiresContinuousChannel(t *testing.T) {
	var c channelHeat
	var f fight
	f.gems.stats = map[string]float64{}
	s := map[string]float64{"Speed": 4, "TorrentLimit": 2, "TorrentInterval": .5, "TorrentStageMore": 30}
	for _, test := range []struct{ at, want float64 }{
		{0, 1}, {.25, 1}, {.5, 1.3}, {.75, 1.3}, {1, 1.6}, {1.25, 1.6}, {1.5, 1.6}, {1.9, 1},
	} {
		f.now = test.at
		if got := c.strike(&f, s); got != test.want {
			t.Fatalf("Время %g, множитель %g вместо %g", f.now, got, test.want)
		}
	}
	if f.gems.stats["TorrentPeakStages"] != 2 {
		t.Fatal("Потерян максимум стадий до прерывания")
	}
}

func TestGloryKeepsOnlyPartOfCost(t *testing.T) {
	v := gloryMeter{need: 50, keepChance: 25}
	for i := range 4 {
		v.earn(float64(i), 50)
		v.spend()
	}
	if v.kept != 20 || v.current != 20 || v.spent != 180 || v.ready(4) {
		t.Fatalf("Неверный остаток славы %+v", v)
	}
}

func TestReflectedCurseScalesOnlySelfPenalty(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{"CursesIgnoringLimit": 1, "ElementalWeaknessPlayerReflected": 40}}
	r.Modifiers.Add("CurseEffectOnSelf", modifier.Increase, -25, "ground")
	r.Modifiers.Add("EnemyColdResist", modifier.Base, -40, "curse")
	reflectedCurses(&r)
	for stat, want := range map[string]float64{"FireResist": -30, "ColdResist": -30, "LightningResist": -30, "ChaosResist": 0, "EnemyColdResist": -40} {
		if got := r.Modifiers.Resolve(stat, nil).Base; got != want {
			t.Errorf("%s равно %g вместо %g", stat, got, want)
		}
	}
}
