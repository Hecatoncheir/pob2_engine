package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestFireSupplyPriorityAndExpiry(t *testing.T) {
	v := fireSupply{fire: 1, delay: 1, verisiumLimit: 2}
	v.drop(0, 8000, 3)
	if !v.spend(1) || v.used != 1 || v.spent != 0 || v.collected != 2 {
		t.Fatalf("Очередь насыщений после первого расхода %+v", v)
	}
	if !v.spend(20) || v.spend(21) || v.spent != 1 {
		t.Fatalf("Подбор на 1-й секунде должен действовать до 21-й %+v", v)
	}
	v.fire = 1
	if v.spend(20) {
		t.Fatal("Начальное насыщение пережило срок действия")
	}
}

func TestGloryPowerDelayDecayAndSpending(t *testing.T) {
	v := gloryMeter{need: 30, fromAttack: .5}
	v.attack(1, 4, 20)
	v.attack(1.49, 1, 20)
	v.attack(1.50, 1, 20)
	if v.current != 20 || v.ready(16.5) {
		t.Fatalf("Слава от двух попаданий %+v", v)
	}
	v.decay(19)
	if v.current != 15 || v.lost != 5 {
		t.Fatalf("Потери после 15 с простоя %+v", v)
	}
	v.earn(19, 100)
	if !v.ready(19) || v.earned != 35 {
		t.Fatalf("Переполнение %+v", v)
	}
	v.spend()
	if v.ready(19) || v.spent != 30 || v.current != 0 {
		t.Fatalf("Повторная оплата %+v", v)
	}
}

func TestGloryOnlyFromOtherSkills(t *testing.T) {
	owner, other := &damageGroup{}, &damageGroup{}
	f := fight{conditional: []*damageGroup{owner}}
	v := &owner.support.combat.gloryMeter
	*v = gloryMeter{need: 50, fromLife: .05}
	f.fromLifeCost(owner, 1000)
	f.fromLifeCost(other, 100)
	if v.current != 5 {
		t.Fatalf("Собственная трата не даёт славу %+v", v)
	}
}

func TestReprieveSpansTwoAttackIntervals(t *testing.T) {
	d := &sharedDefence{single: true, next: .3, interval: 1}
	v := reprieveWindow{slow: buffWindow{end: 1, value: .4}}
	v.delay(d, 0)
	if math.Abs(d.next-.5) > 1e-9 {
		t.Fatal(d.next)
	}
	d.next += d.interval
	v.delay(d, .5)
	if math.Abs(d.next-1.7) > 1e-9 {
		t.Fatal(d.next)
	}
}

func TestFinalStrikeRepeatKeepsAncestor(t *testing.T) {
	g := &damageGroup{drill: &perforate{}, damage: native.SkillDamage{Stats: map[string]float64{"AncestralFinal": 1}}}
	f := fight{}
	f.passive.stats = make(map[string]float64)
	if f.drillBoost(g, false) || !f.drillBoost(g, true) {
		t.Fatal("Усиление должно действовать только на последний удар")
	}
	g.drill.free = true
	f.passive.window = 3
	if !f.drillBoost(g, true) || f.passive.window != 3 || f.passive.stats["AncestralBoosts"] != 1 {
		t.Fatal("Бесплатный повтор должен сохранить усиление без новой траты")
	}
}

func TestDelayedBloodDropsRefreshWithoutStacking(t *testing.T) {
	f := fight{seconds: 14, life: poolBudget{cap: 1000, regen: 20}}
	b := bloodDrops{pending: []float64{1, 3}, duration: 8000, buff: buffWindow{value: 10}}
	b.refill(&f, 0, 14)
	// 14 с по 20 и 10 с по 2. Два пересекающихся окна дают одну прибавку.
	if f.life.regen != 20 || f.life.current != 300 || b.collected != 2 || b.buff.uptime != 10 {
		t.Fatal(f.life.current, b)
	}
}
