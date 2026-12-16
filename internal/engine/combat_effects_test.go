package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestLogEffectsDoNotChangeCombat(t *testing.T) {
	f := fight{seconds: 10, now: 9}
	f.frost.until = 12
	d := native.SkillDamage{
		Stats:  map[string]float64{"LightningAverage": 10, "FireAverage": 30},
		Target: native.Target{Chance: map[string]float64{"Shock": 50, "Ignite": 25}},
	}
	f.logHitEffects(d, 0, true)
	if len(f.log.Effects) != 3 {
		t.Fatal(f.log.Effects)
	}
	f.now = 9.5
	f.consumeFreeze()
	for _, e := range f.log.Effects {
		want := map[string]float64{"shock": .5, "ignite": .25, "freeze": 1}[e.Kind]
		end := 10.
		if e.Kind == "freeze" {
			end = 9.5
		}
		if e.Chance != want || e.Start != 9 || e.End != end {
			t.Fatal(e)
		}
	}
	f.skipLog = true
	f.logHitEffects(d, 0, true)
	if len(f.log.Effects) != 3 {
		t.Fatal("Отображаются эффекты других испытаний")
	}
}

func TestCombatShieldSnapshot(t *testing.T) {
	f := fight{seconds: 10}
	g := &damageGroup{}
	f.record(g, "use", 0, 0)
	shield := 20.
	f.logShield = &shield
	f.record(g, "use", 0, 0)
	shield = 0
	f.record(g, "use", 0, 0)
	events := f.log.Events
	if events[0].Shield != nil || *events[1].Shield != 20 || *events[2].Shield != 0 {
		t.Fatal("Снимок щита должен отличать отсутствие данных от нуля")
	}
}

func TestCombatEffectLimitAndConsumption(t *testing.T) {
	f := fight{seconds: 5, now: 2}
	f.effectWindow("electrocute", 1, 4, 1)
	f.hazards.electric = shockEvents{expires: 4, uses: 1, interval: 2, next: 2}
	f.consumeElectric()
	if f.log.Effects[0].End != 2 {
		t.Fatal(f.log.Effects)
	}
	for range eventDisplayLimit {
		f.effectWindow("ignite", 2, 3, .5)
	}
	if f.log.EffectsOmitted != 1 || f.log.Omitted != 0 {
		t.Fatal(f.log.EffectsOmitted)
	}
}
