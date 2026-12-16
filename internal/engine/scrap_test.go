package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestScrapGrenade(t *testing.T) {
	w, m := grenadeCase(t, "GasGrenade")
	const id = "Metadata/Items/Gem/SkillGemScrapCollector"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups = append(m.Groups, boltGroup(id))
	m.Groups[1].Gems[0].Level = 10
	m.Groups[1].Gems[0].Quality = 0
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "20"}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"Group1Uses": 11, "ScrapChance": 65, "ScrapCreated": 6, "ScrapRemaining": 2, "OrdnanceSpent": 1, "OrdnanceRemaining": 0,
	})
	assertDamageBins(t, r.CombatLog)
	m.Config["remnantDistancePct"] = build.ConfigValue{Value: "101"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group1Uses": 10, "ScrapCollected": 0, "OrdnanceSpent": 0})
	m.Groups[1].Gems[0].Quality = 20
	m.Config["initialOrdnance"] = build.ConfigValue{Value: "9"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"OrdnanceLimit": 4, "InitialOrdnance": 4, "OrdnanceSpent": 4})
}

func TestScrapDelayAndOverflow(t *testing.T) {
	v := scrapStock{chance: 0.5, extra: 0.25, limit: 3, cost: 4, effect: 1, delay: 3}
	v.drop(1, 7)
	v.drop(2, 1)
	v.collect(4)
	if v.parts != 3 || v.available != 0 || v.created != 5 {
		t.Fatal(v)
	}
	v.collect(5)
	if v.parts != 1 || v.available != 1 || len(v.pending) > 0 {
		t.Fatal(v)
	}
	v.drop(6, 24)
	v.collect(9)
	if v.available != 3 || v.gained != 3 || v.lost != 2 || v.parts != 0 {
		t.Fatal(v)
	}
}

func TestOrdnancePreservesCooldownAndRequiresPayment(t *testing.T) {
	f := fight{scrap: scrapStock{available: 1}}
	g := damageGroup{link: &linkedAction{useStock: useStock{stock: 1}}}
	s := map[string]float64{"ManaCost": 20, "StoredUses": 1, "Cooldown": 5}
	g.damage.Stats = s
	a := &g.link.useStock
	f.useOrdnance(a, s)
	if a.stock != 0 || a.next != 5 || f.scrap.available != 1 {
		t.Fatal(a, f.scrap)
	}
	f.now = 1
	if g.spendUse(&f) || f.scrap.available != 1 || f.scrap.spent != 0 {
		t.Fatal(a, f.scrap)
	}
	f.mana.current = 20
	if !g.spendUse(&f) || f.scrap.spent != 1 || f.mana.current != 0 || a.next != 5 {
		t.Fatal(a, f.scrap)
	}
	if f.stockReady(a, s) {
		t.Fatal(a, f.scrap)
	}
	f.now = 5
	if !f.stockReady(a, s) || a.stock != 1 {
		t.Fatal(a, f.scrap)
	}
}

func TestBloodRemnantDelayedExtra(t *testing.T) {
	f := fight{seconds: 9}
	v := &f.remnants
	*v = lifeRemnants{collect: true, gain: 10, chance: 0.5, limit: 100, delay: 3}
	v.pickup(&f)
	f.advance(1)
	v.pickup(&f)
	f.advance(3)
	if v.restored != 10 || len(v.pending) != 2 {
		t.Fatal(v)
	}
	f.advance(4)
	if v.restored != 30 || v.bonus != 1 || f.life.current != 30 {
		t.Fatal(v)
	}
}
