package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestFrozenVortexOverlap(t *testing.T) {
	// 10 в первую секунду, затем 20 в течение трёх секунд, затем 5 ещё секунду.
	v := childAttack{hit: &damageGroup{damage: native.SkillDamage{
		DotType: "Cold", Stats: map[string]float64{}, Target: native.Target{Resist: map[string]float64{"Cold": 20}},
	}}, kill: &killEffect{zones: []icyZone{{1, 4, 10}, {2, 5, 20}, {3, 6, 5}}}}
	stats := map[string]float64{}
	v.finishVortex(10, stats)
	if v.hit.damage.Stats["DotDPS"] != 7.5 || stats["FrozenVortexDPS"] != 6 {
		t.Fatal(stats, v.hit.damage.Stats)
	}
}

func TestRunicBreakPayment(t *testing.T) {
	f := fight{armour: &armourEvents{broken: true, base: 100}}
	f.gems.stats = map[string]float64{}
	f.chainState.ward = 17
	f.chainState.capacity = 18
	v := &childAttack{hit: &damageGroup{}, event: onRunicBreak, ward: 18, projectiles: 7}
	g := &damageGroup{children: []*childAttack{v}}
	if f.runicBreak(g) || f.chainState.ward != 17 || v.casts != 0 {
		t.Fatal("Потрачен неполный запас защиты")
	}
	f.chainState.ward = 18
	if !f.runicBreak(g) || f.chainState.ward != 0 || v.casts != 1 || v.hit.strikes != 0 || f.gems.stats["RuneforgedProjectiles"] != 7 {
		t.Fatal(v, f.gems.stats)
	}
}
