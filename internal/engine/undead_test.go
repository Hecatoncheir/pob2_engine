package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestHuskDecay(t *testing.T) {
	// В 1.0.1 потеря 6% растёт на четверть каждую секунду. За 7 с
	// теряется 0.06 × (1.25⁷ − 1) / 0.25, остаток уходит на восьмой.
	rate := clientmeta.Actions(clientmeta.HuskGem)[0].Root.Parts[0].Stats
	growth := 1 + rate["husk_decay_rate_increase_+%_final"]/100
	got := huskDeath(20, rate["zombie_base_decay_rate_permyriad"]/10000, growth, 0)
	seventh := math.Pow(1.25, 7)
	want := 7 + (1-.06*(seventh-1)/.25)/(.06*seventh)
	if math.Abs(got-want) > 1e-8 {
		t.Fatal(got, want)
	}
	if huskDeath(3, .06, 1.5, 0) != 3 || huskDeath(10, .06, 1.5, .94) != 1 {
		t.Fatal("Нарушена граница существования оболочки")
	}
	if huskDeath(4, .06, 1.5, -1) != 4 {
		t.Fatal("Восстановление не ограничено максимумом жизни")
	}
}

func TestClericRace(t *testing.T) {
	for _, test := range []struct {
		delay           float64
		cleric, natural int
	}{{1, 0, 2}, {1.2, 0, 2}, {3, 1, 1}, {8, 2, 0}} {
		f := fight{seconds: 10}
		s := map[string]float64{}
		f.gems.stats = s
		v := &f.gems.revival
		p := &minionPack{count: 2, group: &damageGroup{}}
		p.setRecent(build.Model{})
		v.packs = []*minionPack{p}
		v.delay = test.delay
		v.clerics.units = []cleric{{prefix: "Group1", cast: 1.2, cooldown: 5, stop: 10}}
		v.kill(2, 0)
		for range 10 {
			f.reviveStep()
			if v.fallen == 0 {
				break
			}
			next := v.boundary(f.seconds)
			if next <= f.now {
				t.Fatal("Таймер остановился", f.now)
			}
			f.now = next
		}
		if p.dead != 0 || v.fallen != 0 || int(s["ClericRevived"]) != test.cleric || int(s["SkeletonsRevived"]) != test.natural {
			t.Fatal(test, s)
		}
	}
}

func TestClericHealingByLevel(t *testing.T) {
	if clientmeta.ClericHealing(1) != 776./60 || clientmeta.ClericHealing(10) != 148.75 || clientmeta.ClericHealing(40) != 136534./60 {
		t.Fatal("Изменились значения лечения")
	}
}

func TestDistinctArsonistTargets(t *testing.T) {
	w, m := arsonistExplosionBuild(t)
	for k, v := range map[string]string{"rotationSeconds": "10", "allyLifePercent": "30", "minionCommandCooldown": "3", "alliedMinionsInRange": "2"} {
		m.Config[k] = build.ConfigValue{Value: v}
	}
	checkValues(t, modelResult(t, w, m), map[string]float64{"MinionCommands": 2, "ArsonistConsumed": 2, "Group1CommandHits": 2})
}
