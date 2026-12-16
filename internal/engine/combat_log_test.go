package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestTimelineConservation(t *testing.T) {
	w, m := rotationModel(t)
	r := modelResult(t, w, m)
	l := r.CombatLog
	if l == nil || len(l.Events) == 0 || l.Trial {
		t.Fatal(l)
	}
	assertDamageBins(t, l)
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
	l.DamageByType = make([]map[string]float64, 5)
	for i := range l.Bins {
		l.DamageByType[i] = map[string]float64{}
	}
	var parts native.HitParts
	parts.Add("Chaos", 12)
	parts.Add("Fire", 28)
	spreadEffect(&l, &l.Events[0], 40, parts)
	assertDamageBins(t, &l)
	for i, n := range []float64{10, 10, 10, 0, 10} {
		if l.Bins[i] != n || l.DamageByType[i]["Chaos"] != n*.3 || l.DamageByType[i]["Fire"] != n*.7 {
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
	f.finishLog(&r, false, nil)
	if r.CombatLog.Omitted != 3 || len(r.CombatLog.Bins) != 0 || len(r.CombatLog.DamageByType) != 0 {
		t.Fatal("неполный журнал")
	}
}

func assertDamageBins(t *testing.T, log *calculation.CombatLog) {
	t.Helper()
	if len(log.Bins) != len(log.DamageByType) || len(log.Bins) == 0 {
		t.Fatal("Пропущены интервалы урона")
	}
	for i, total := range log.Bins {
		var sum float64
		for _, v := range log.DamageByType[i] {
			if v <= 0 {
				t.Fatal(i, v)
			}
			sum += v
		}
		if math.Abs(sum-total) > 1e-8 {
			t.Fatal(i, log.DamageByType[i], total)
		}
	}
}

func TestDamageTypesAcrossIntervals(t *testing.T) {
	g := &damageGroup{index: 1, damage: native.SkillDamage{
		Stats:  map[string]float64{"PhysicalAverage": 10, "ColdAverage": 40, "LightningAverage": 20, "Duration": 2},
		Target: native.Target{Resist: map[string]float64{"Cold": 50, "Lightning": -50}},
	}}
	f := fight{seconds: 2}
	f.recordStrike(g, 1)
	profile := damageProfile{totalDPS: 40, impactDPS: 30}
	profile.addHits(g, g.damage.Calculate(1, nil), 1, 0, 0)
	profile.addEffects(g, 0, 0, 2, 8)
	r := calculation.Result{Stats: map[string]float64{"FullDPS": 40, "Group1DPS": 40, "Group1ImpactDPS": 30}}
	f.finishLog(&r, false, map[combatKey]damageProfile{{group: 1}: profile})
	assertDamageBins(t, r.CombatLog)
	for i, want := range []map[string]float64{
		{"Physical": 10, "Cold": 20, "Lightning": 30, "Chaos": 2, "Fire": 8},
		{"Chaos": 2, "Fire": 8},
	} {
		for k, amount := range want {
			if got := r.CombatLog.DamageByType[i][k]; got != amount {
				t.Fatalf("Секунда %d, %s: получено %v, ожидалось %v", i, k, got, amount)
			}
		}
	}
}

func TestStormTrialDamageBins(t *testing.T) {
	w, m := stormModel(t)
	r := modelResult(t, w, m)
	log := r.CombatLog
	if log == nil || !log.Trial {
		t.Fatal("Нет данных отдельного боя")
	}
	assertDamageBins(t, log)
	var lightning float64
	for _, row := range log.DamageByType {
		lightning += row["Lightning"]
	}
	if lightning <= 0 {
		t.Fatal("Нет урона молнией")
	}
}
