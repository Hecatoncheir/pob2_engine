package engine

import "testing"

func TestBlueFlameUntilExpiry(t *testing.T) {
	var f fight
	b := &f.gems.burns
	b.enabled, b.exclusive = true, true
	var first, second damageGroup
	f.gems.igniteUntil = 4
	if !f.gems.blocksIgnition(&second, 3.999) || f.gems.blocksIgnition(&second, 4) {
		t.Fatal("Новый поджог разрешён только с момента окончания предыдущего")
	}
	b.record(activeBurn{owner: &first, applied: 10, original: 10, expires: 4, originalUntil: 4})
	f.gems.extinguish(1.5)
	b.advance(4)
	if first.burnDamage != 15 || f.gems.blocksIgnition(&second, 2) {
		t.Fatalf("После снятия поджога осталось %.2f урона", first.burnDamage)
	}
}

func TestBlueFlameDiscardOldTick(t *testing.T) {
	var f fight
	f.now, f.gems.igniteUntil = 1, 5
	f.gems.burns.serial = 2
	// После снятия и повторного наложения старый разряд не должен обращаться к цели.
	blueFlame{}.strike(&f, 1, 100)
}

func TestGasGrowthReplacesWeakerCloud(t *testing.T) {
	var p poisonSeries
	near := damageGroup{gas: &gasSource{radius: 1, duration: 5}}
	far := damageGroup{gas: &gasSource{radius: 1, duration: 4, growth: .25, cap: .5}}
	far.gas.contactDelay = far.gas.reachDelay(1.5)
	p.spawnGas(&near, 1, 10, 1)
	p.spawnGas(&far, 1, 20, 1)
	p.advance(5)
	// Два первых и последний отрезки по секунде получает слабое облако.
	if near.poisonDamage != 30 || far.poisonDamage != 40 {
		t.Fatalf("Урон двух облаков %g и %g", near.poisonDamage, far.poisonDamage)
	}
	if far.gas.reachDelay(1.51) != 4 {
		t.Fatal("Облако превысило предельный радиус")
	}
}

func TestPredatorCommandOncePerWolf(t *testing.T) {
	state := predatorState{orders: []float64{1.5}, marks: []lunarWindow{{1, 2, 45}}}
	for range 2 {
		cursor := 0
		if state.commanded(0, 1, &cursor) || !state.commanded(1, 2, &cursor) || state.commanded(1, 2, &cursor) {
			t.Fatal("Каждый волк должен получить приказ ровно один раз")
		}
	}
	if state.factor(.99) != 1 || state.factor(1) != 1.45 || state.factor(2) != 1 {
		t.Fatal("Бонус метки вышел за пределы её действия")
	}
}
