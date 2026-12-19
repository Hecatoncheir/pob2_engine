package native

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Клиент 27491293, дерево 1.0.0. Допуск expectStats равен 1e-8.
// Вместимость щита при смешанном уроне равна 100 × 350 / (350 + 30).
func TestIncomingExample(t *testing.T) {
	b, err := os.ReadFile("../../../testdata/native/incoming.json")
	if err != nil {
		t.Fatal(err)
	}
	var p Plan
	if err = json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	r, err := Calculate(p, "")
	if err != nil {
		t.Fatal(err)
	}
	if clientmeta.ClientBuild() != "27491293" || r.Tree != "1.0.0" || r.Status != "partial" {
		t.Fatal(r.Tree, r.Issues)
	}
	expectStats(t, r.Derived, map[string]float64{
		"IncomingHit": 740, "LifeUnreserved": 100, "ManaUnreserved": 40, "BlockChance": 25, "BlockChanceMax": 50,
		"EstimatedFireHitTaken": 100, "EstimatedColdHitTaken": 100, "EstimatedLightningHitTaken": 120,
		"EstimatedChaosHitTaken": 30, "EstimatedHitTaken": 350, "EstimatedAverageHitTaken": 210,
		"EstimatedLifeLoss": 100, "EstimatedManaLoss": 0, "EstimatedShieldLoss": 100,
		"EffectiveHitPool": (100 + 100.0*350/380) * 740 / 210,
	})
	p.Encounter.ColdHit = -1
	if _, err := Calculate(p, ""); err == nil {
		t.Error("Принят отрицательный урон")
	}
}

func TestBlockCapAndWarbringer(t *testing.T) {
	r, err := AllocatedWithConditions("Warrior", 2, []int{23005, 52068, 10072}, nil, nil, Conditions{})
	if err != nil {
		t.Fatal(err)
	}
	e := Encounter{PhysicalHit: 1000}
	s := map[string]float64{"LifeUnreserved": 100}
	e.Apply(1, s, r.Modifiers)
	expectStats(t, s, map[string]float64{"BlockChance": 0, "ShieldBlock": 0})
	r.Modifiers.Add("ShieldBlock", modifier.Base, 26, "shield")
	r.Modifiers.Add("BlockChance", modifier.Increase, 192, "gear")
	e.Apply(1, s, r.Modifiers)
	expectStats(t, s, map[string]float64{"ShieldBlock": 35, "BlockChance": 75, "BlockChanceMax": 75, "BlockChanceUncapped": 105, "BlockChanceOverCap": 30, "EstimatedBlockedHitTaken": 150, "EstimatedAverageHitTaken": 362.5})
	for _, key := range []string{"stunned", "heavyStunned", "frozen", "unblockable"} {
		e.Conditions = Conditions{key: true}
		e.Apply(1, s, r.Modifiers)
		expectStats(t, s, map[string]float64{"BlockChanceForHit": 0, "EstimatedAverageHitTaken": 1000})
	}
}

func TestShiftBeforeMitigation(t *testing.T) {
	r, err := AllocatedWithConditions("Witch", 1, []int{18348}, nil, nil, Conditions{})
	if err != nil {
		t.Fatal(err)
	}
	s := map[string]float64{"LifeUnreserved": 1000, "FireResist": 75, "ColdResist": -25, "LightningResist": 0}
	e := Encounter{PhysicalHit: 100, ColdHit: 100, LightningHit: 100}
	e.Apply(1, s, r.Modifiers)
	expectStats(t, s, map[string]float64{"EstimatedPhysicalHitTaken": 85, "EstimatedFireHitTaken": 13.75, "EstimatedColdHitTaken": 100, "EstimatedLightningHitTaken": 80, "EstimatedHitTaken": 278.75})
	var mods modifier.List
	mods.Add("PhysicalAsCold", modifier.Base, 50, "tree")
	mods.Add("ColdAsFire", modifier.Base, 100, "tree")
	if got := (incoming{100, 0, 20}).convert(mods); got != (incoming{50, 20, 50}) {
		t.Fatal(got)
	}
}

func TestPoolLimits(t *testing.T) {
	for _, tc := range []struct {
		p    protectionPools
		want float64
	}{
		{protectionPools{life: 100, shield: 200, shieldCost: 2}, 200},
		{protectionPools{life: 100, shield: 1000, shieldCost: 1, bypass: .5}, 200},
		{protectionPools{life: 100, shield: 1000, shieldCost: 1, bypass: 1}, 100},
		{protectionPools{life: 100, mana: 500, shieldCost: 1, manaFraction: .2}, 125},
		{protectionPools{life: 100, mana: 30, shieldCost: 1, manaFraction: 1}, 130},
	} {
		if got := tc.p.capacity(); got != tc.want {
			t.Error(tc, got)
		}
	}
}
func TestChaosAndMana(t *testing.T) {
	e := Encounter{ChaosHit: 100}
	r := passives(t, Conditions{}, 45918)
	s := map[string]float64{"LifeUnreserved": 100, "ManaUnreserved": 30, "EnergyShield": 40, "ChaosResist": 0}
	e.Apply(1, s, r.Modifiers)
	expectStats(t, s, map[string]float64{"EstimatedShieldLoss": 40, "EstimatedManaLoss": 30, "EstimatedLifeLoss": 50, "EffectiveHitPool": 150})
	r = passives(t, Conditions{}, 56349)
	s = map[string]float64{"LifeUnreserved": 1, "ChaosResist": -60}
	e.Apply(1, s, r.Modifiers)
	expectStats(t, s, map[string]float64{"NoExpectedHitDamage": 1, "EstimatedChaosHitTaken": 0, "EstimatedLifeLoss": 0})
	if _, ok := s["EffectiveHitPool"]; ok {
		t.Error("Нельзя показывать конечное EHP при иммунитете")
	}
}
func TestConditionalBlockAndResists(t *testing.T) {
	flag := Conditions{"hasTotem": true, "surrounded": true}
	r := passives(t, flag, 19546, 18419, 10681)
	expectStats(t, r.Stats, map[string]float64{"blockChancePct": 30, "fireResist": 10, "coldResist": 10, "lightningResist": 10, "fireResistMax": 1})
	r.Modifiers.Add("ShieldBlock", modifier.Base, 26, "shield")
	s := map[string]float64{}
	Encounter{}.Apply(1, s, r.Modifiers)
	expectStats(t, s, map[string]float64{"BlockChanceMax": 54, "BlockChance": 33})
	off := passives(t, Conditions{}, 19546, 18419, 10681)
	if off.Stats["fireResist"] != 0 || off.Stats["blockChancePct"] != 0 {
		t.Fatal(off.Stats)
	}
}

// Сопротивления меняются до проверки брони. Шанс нельзя заменить
// средним сопротивлением к огню до применения нелинейной формулы.
func TestSeraphsHeartUsesTwoHits(t *testing.T) {
	hit := incoming{physical: 100, fire: 500, chaos: 200}
	stats := func(resist float64) map[string]float64 {
		return map[string]float64{"FireResist": resist, "ChaosResist": resist, "FireArmour": 750, "PhysicalReductionMax": 90}
	}
	regular, _ := hit.mitigate(stats(0), nil)
	protected, _ := hit.mitigate(stats(90), nil)
	s := stats(0)
	s["SeraphsHeartChancePct"] = 20
	got, ok := hit.expectedHit(s, nil)
	if !ok || s["FireResist"] != 0 || s["ChaosResist"] != 0 {
		t.Fatal(s)
	}
	for i := range got {
		if math.Abs(got[i]-(.8*regular[i]+.2*protected[i])) > 1e-8 {
			t.Fatal(got, regular, protected)
		}
	}
}
