package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestPackRange(t *testing.T) {
	for id, want := range map[string][3]float64{wolfPack: {35, 5, 800}, hyenaPack: {38, 8, 1000}, werewolfPack: {52.5, 5, 1170}} {
		p, ok := clientmeta.Pack(id)
		got := [3]float64{packBase(50, p.DamagePct), p.CritPct, p.AttackMS}
		if !ok || got != want {
			t.Errorf("%s %v", id, got)
		}
	}
}

func TestCompanionDebuff(t *testing.T) {
	// Два удара на 1-й и 2-й секундах. С 2 до 5 с действуют оба шанса.
	for _, tc := range []struct{ end, chance, want float64 }{
		{1, .25, 0}, {6, .25, .25 + 3*(1-.75*.75) + .25}, {3, 1, 2}, {10, 0, 0},
	} {
		got := expectedDebuff([]float64{2, 1}, tc.end, 4, tc.chance)
		if got != tc.want {
			t.Errorf("%v получено %v", tc, got)
		}
	}
}

func TestCompanionDeath(t *testing.T) {
	p := fightingPet{count: 3, spawnGap: .1, rate: 1, uptime: 3, pack: &packFight{firstDeath: .5}}
	if p.recentStrikes(1, 4) != 0 || p.recentStrikes(1.11, 4) != 1 || p.recentStrikes(4, 4) != 6 || p.recentStrikes(8, 4) != 0 {
		t.Fatal("Удары до появления или после гибели")
	}
}

func TestHandSingleConsumption(t *testing.T) {
	p := sniperMark{remaining: 1}
	if p.consume(.1, 0) != 0 {
		t.Fatal("Промах израсходовал метку")
	}
	sum := p.consume(.1, 1) + p.consume(.1, 1)
	if math.Abs(sum-.19) > 1e-10 || math.Abs(p.consume(1, 2)-.81) > 1e-10 || p.consume(1, 1) != 0 {
		t.Fatal("Повторное потребление одной метки")
	}
}
