package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestPactBeforePrice(t *testing.T) {
	f := fight{}
	f.gems.stats = map[string]float64{"PactManaPct": 7.1, "PactFirePct": 4, "Mana": 1000}
	g := damageGroup{id: rotationGem("SkillGemFireball", 10).ID}
	g.damage.Stats = map[string]float64{"ManaCost": 20, "BaseManaCost": 20}
	for _, tc := range []struct{ mana, cost, gain float64 }{{650, 162, 48}, {649, 91, 24}, {500, 91, 20}, {99, 91, 0}} {
		f.mana.current = tc.mana
		cost := f.manaPrice(&g)
		f.payMana(&g, cost)
		f.spellPaid(&g, tc.mana, cost)
		if cost != tc.cost || g.magic.fire != tc.gain {
			t.Fatalf("При %g маны получены расход %g и бонус %g", tc.mana, cost, g.magic.fire)
		}
	}
	g.damage.Mods.Add("NoManaCost", modifier.Base, 1, "test")
	g.damage.Stats["ManaCost"] = 0
	if f.manaPrice(&g) != 0 {
		t.Fatal("У бесплатных чар появилась цена")
	}
}

func TestTempestEndsAtZero(t *testing.T) {
	f := fight{seconds: 8, mana: poolBudget{cap: 100, current: 30, regen: 2}}
	f.gems.stats = map[string]float64{}
	storm := &f.gems.magic.storm
	*storm = manaStorm{end: 6, bonusEnd: 8, drain: 12}
	if f.stormBoundary(4) != 3 {
		t.Fatal("Неверное время опустошения запаса маны")
	}
	f.until(4)
	if f.mana.current != 2 || f.gems.stats["TempestDrain"] != 36 || storm.bonusEnd != 3 {
		t.Fatalf("После исчезновения бури мана должна восстанавливаться, получено %g, %+v", f.mana.current, storm)
	}
}

func TestTempestRequiresManaFlask(t *testing.T) {
	f := fight{seconds: 10, mana: poolBudget{current: 100}}
	f.gems.stats = map[string]float64{"Mana": 100, "StormGainPct": 58}
	f.openStorm()
	if f.gems.magic.storm.end != 0 {
		t.Fatal("Вечная буря появилась без флакона")
	}
}

func TestVoltageConsumedOnce(t *testing.T) {
	f := fight{now: 1, seconds: 20}
	f.gems.stats = map[string]float64{}
	a := clientmeta.Actions("Metadata/Items/Gem/SkillGemVoltaicMark")[0].Root
	mark := damageGroup{rite: &gemRite{id: a.ID, level: 10, part: a.Parts[0]}}
	mark.damage.Stats = map[string]float64{"VoltageExtra": 30}
	f.castMagic(&mark)
	if f.markBuildup() != 1.3 || f.gems.magic.voltaic.at(1) != 0 {
		t.Fatal("Бонус появился до электризации")
	}
	f.popVoltage()
	f.popVoltage()
	if f.markBuildup() != 1 || f.gems.stats["VoltageActivations"] != 1 || f.gems.magic.voltaic.at(10) != 30 || f.gems.magic.voltaic.at(11) != 0 {
		t.Fatal("Нарушена длительность Громовой метки")
	}
}

func TestAnimusOverflow(t *testing.T) {
	f := fight{life: poolBudget{current: 200}}
	f.gems.stats = map[string]float64{"MaxRunicWard": 100}
	f.chainState.capacity, f.chainState.ward = 100, 90
	f.gems.magic.overflow = 50
	a := clientmeta.Actions(rotationGem("SkillGemAnimusExchange", 10).ID)[0].Root
	f.exchangeWard(&gemRite{id: a.ID, level: 10, part: a.Parts[0]})
	if f.life.spent != 200 || f.chainState.ward != 150 || f.gems.stats["AnimusWardRecovered"] != 60 {
		t.Fatal("Не соблюдены остаток жизни или предел оберега")
	}
}

func TestTimeSnapKeepsOwnCooldown(t *testing.T) {
	f := fight{now: 3}
	f.gems.stats = map[string]float64{}
	a := damageGroup{ready: 12}
	a.damage.Stats = map[string]float64{"Cooldown": 9, "StoredUses": 3}
	b := a
	b.grenade = &useStock{stock: 1, next: 7}
	f.gems.timeMagic.groups = []*damageGroup{&a, &b}
	f.resetCooldowns(&a)
	if a.ready != 12 || b.grenade.stock != 3 || b.ready != 3 || f.gems.stats["TimeSnapResets"] != 1 {
		t.Fatal("Не восстановлены применения или сброшена собственная перезарядка")
	}
}

func TestRiftResetsOnlyPhasedDamage(t *testing.T) {
	f := fight{defence: &sharedDefence{}}
	f.gems.stats = map[string]float64{}
	p := &f.defence.series
	p.phased = []delayedDamage{{at: 5, amount: 7}, {at: 6, amount: 3}}
	f.mystic.shared = &p.shield
	f.gems.timeMagic = timeMagic{interval: .25, past: make([]riftSnapshot, 16)}
	for i := range 18 {
		f.now = float64(i) * .25
		f.life.current = float64(200 - i)
		f.mana.current = float64(i)
		p.shield = 40 - f.now
		f.snapshotRift()
	}
	f.rewind(&damageGroup{rite: &gemRite{id: riftAction}})
	if len(p.phased) > 0 || f.life.current != 198 || f.mana.current != 2 || p.shield != 39.5 || f.gems.stats["RiftDelayedPrevented"] != 10 {
		t.Fatal("Восстановлен неверный снимок или остался отложенный урон")
	}
}

func TestAffinityThresholdAndDecay(t *testing.T) {
	v := elementalState{amounts: [3]float64{29}}
	s := map[string]float64{"AffinityGain": 9, "AffinityLoss": 3, "AffinityDelay": 8, "AffinityDecay": 10, "AffinityMorePer30Pct": 3}
	if v.more(s, 0) != 0 {
		t.Fatal("Бонус до порога")
	}
	v.amounts[0]++
	if v.more(s, 0) != .03 {
		t.Fatal("Шаг Триединства по описанию GGG равен 30")
	}
	v.decay(s, 0, 8.5)
	if v.amounts[0] != 25 {
		t.Fatal("Потери до восьмой секунды")
	}
}

func TestUnboundDoesNotDuplicateDamage(t *testing.T) {
	f := fight{seconds: 15}
	f.gems.stats = map[string]float64{"UnboundRequired": 100, "UnboundMorePct": 50, "UnboundInitial": 94, "UnboundDuration": 8.9, "UnboundCooldown": 12}
	f.openElements()
	g := damageGroup{}
	f.gainFury(&g, "Freeze")
	f.gainFury(&g, "Ignite")
	d := native.SkillDamage{Stats: map[string]float64{"FireAverage": 100, "PhysicalAverage": 50, "AverageDamage": 150}}
	boosted := f.elementalHit(&g, d)
	if boosted.IgniteBase() != 200 || boosted.ShockBase() != 200 || boosted.Stats["AverageDamage"] != 200 || f.gems.elements.fury != 0 {
		t.Fatal("Усиление должно действовать только на стихии, а в состояния вносит вклад весь удар")
	}
	f.now = 9
	if f.elementalHit(&g, d).IgniteBase() != 100 {
		t.Fatal("Не закончилось Воплощение")
	}
	avg := g.support.procs.mean(d, 2)
	if math.Abs(avg.IgniteBase()-150) > 1e-8 || avg.ShockBase() != 100 {
		t.Fatal("Не учтена длительность усиления")
	}
}
