package engine

import "testing"

func TestIgniteRefreshOnlyAddsUncoveredTime(t *testing.T) {
	var g damageGroup
	h := burnHistory{}
	// Первый поджог действует 5 с, после продления — 7 с.
	// Последние 3 с перекрывает слабый поджог с уроном 20.
	h.record(activeBurn{owner: &g, applied: 30, expires: 7, duration: 5, original: 30, originalUntil: 5})
	h.advance(4)
	h.record(activeBurn{owner: &g, applied: 20, expires: 9, duration: 5, original: 20, originalUntil: 9})
	h.advance(10)
	if g.burnDamage != 20 || len(h.active) > 0 {
		t.Fatal(g.burnDamage, h.active)
	}
}

func TestIgniteRefreshAfterCriticalHit(t *testing.T) {
	r := powerModel(t, "Fireball", "Metadata/Items/Gems/SupportGemEternalFlameThree", map[string]string{"critChance": "100", "igniteChance": "100"})
	checkValues(t, r, map[string]float64{"IgniteRefreshes": 1, "Group1BonusIgniteDPS": 0})
}

func TestIgniteFrostfireConsumesOnce(t *testing.T) {
	r := powerModel(t, "Fireball", "Metadata/Items/Gems/SupportGemFrostfire", map[string]string{"enemyFrozen": "true", "critChance": "100", "igniteChance": "100"})
	checkValues(t, r, map[string]float64{"FrostfireConsumed": 1, "Group1BonusIgniteDPS": r.Stats["IgniteDPS"] * .25 * 5 / 10})
	f := fight{now: 1}
	f.gems.stats = map[string]float64{}
	f.frost.until = 4
	f.hazards.freezeUses = 2
	g := damageGroup{}
	g.support.burn = burnEffects{frozen: 25, extra: 25}
	if f.frostfire(&g) != 1.75 || f.frostfire(&g) != 1 || f.frost.until != 1 || f.hazards.freezeUses != 0 {
		t.Fatal("Заморозка должна расходоваться целиком")
	}
}
