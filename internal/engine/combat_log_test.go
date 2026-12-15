package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"math"
	"testing"
)

func TestTimelineConservation(t *testing.T) {
	w, m := rotationModel(t)
	r := modelResult(t, w, m)
	l := r.CombatLog
	if l == nil || len(l.Events) == 0 || l.Trial {
		t.Fatal(l)
	}
	var sum float64
	for _, n := range l.Bins {
		sum += n
	}
	if math.Abs(sum-l.Seconds*r.Stats["FullDPS"]) > 1e-6 {
		t.Fatal(sum, r.Stats["FullDPS"])
	}
	for i, e := range l.Events {
		if i > 0 && e.At < l.Events[i-1].At || e.Mana < 0 || e.Life < 1 {
			t.Fatal(e)
		}
	}
}
func TestTimelineWindows(t *testing.T) {
	l := calculation.CombatLog{Seconds: 5, Bins: make([]float64, 5), Events: []calculation.CombatEvent{
		{At: 0, Group: 1, Duration: 2, Weight: 1}, {At: 1, Group: 1, Duration: 2, Weight: 1}, {At: 4, Group: 1, Duration: 1, Weight: 1}}}
	spreadEffect(&l, &l.Events[0], 40)
	for i, n := range []float64{10, 10, 10, 0, 10} {
		if l.Bins[i] != n {
			t.Fatal(l.Bins)
		}
	}
	s := map[string]float64{"EnemyHitPool": 31}
	estimateDefeat(&l, s)
	if s["TimelineKillSeconds"] != 5 {
		t.Fatal(s)
	}
}
func TestTimelineLimit(t *testing.T) {
	f := fight{seconds: 1}
	for range eventDisplayLimit + 3 {
		f.record(&damageGroup{}, "use", 0, 0)
	}
	r := calculation.Result{}
	f.finishLog(&r, false)
	if r.CombatLog.Omitted != 3 || len(r.CombatLog.Bins) != 0 {
		t.Fatal("неполный журнал")
	}
}
