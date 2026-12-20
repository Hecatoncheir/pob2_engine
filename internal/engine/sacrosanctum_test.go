package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestSacrosanctumWording(t *testing.T) {
	w := newSession(t)
	w.Items = []baseItem{{Name: "Corvus Mantle", Slots: []string{"Body Armour"}, Defence: [3]float64{218, 0, 61}, Item: clientmeta.Item{ID: "Metadata/Items/Armours/BodyArmours/Test"}}}
	for _, text := range []string{
		"+2 to Limit of Minions summoned by Temporary Minion Skills\n20% of Damage taken Recouped as Life\nDamage taken Recouped as Life is also Recouped as Energy Shield",
		"Temporary Minion Skills have +2 to Limit of Minions summoned\n20% of Damage taken Recouped as Life\nDamage taken Recouped as Life is also Recouped as Energy Shield",
		"+2 к лимиту приспешников, призываемых умениями временных приспешников\n20% полученного урона восполняется в виде здоровья\nВосполняемый в виде здоровья получаемый урон также восполняется в виде энергетического щита",
	} {
		e := w.parseItem("Rarity: UNIQUE\nSacrosanctum\nCorvus Mantle\n--------\n" + text + "\nRune sockets: 2\nRune: RuneEnhancePerfect\nRune: RuneEnhancePerfect")
		if len(e.unknown) != 0 || e.mods.Resolve("TemporaryMinionLimit", nil).Base != 2 || e.mods.Resolve("LifeRecoup", nil).Base != 20 || e.mods.Resolve("LifeRecoupAlsoEnergyShield", nil).Base != 1 {
			t.Fatal("Не разобраны свойства", e.unknown, e.mods)
		}
		if e.mods.Resolve("Evasion", nil).Known || e.mods.Resolve("Armour", nil).Base <= 218 || e.mods.Resolve("EnergyShield", nil).Base <= 61 {
			t.Fatal("Неверная область действия рун", e.mods)
		}
	}
}

func TestSacrosanctumMixedHit(t *testing.T) {
	s := map[string]float64{"LifeUnreserved": 300, "EnergyShield": 200, "EstimatedHitTaken": 100, "DefenceRollFactor": 1, "EstimatedPhysicalHitTaken": 60, "EstimatedColdHitTaken": 40}
	r := calculation.Result{Stats: s}
	for key, value := range map[string]float64{"LifeRecoup": 78, "PhysicalLifeRecoup": 20, "EnergyShieldRecoup": 4, "ElementalEnergyShieldRecoup": 30, "LifeRecoupAlsoEnergyShield": 1, "ManaRecoup": 4} {
		r.Modifiers.Add(key, modifier.Base, value, "test")
	}
	recoupStats(&r)
	recoupStats(&r)
	// 82% от всего удара, дополнительно 20% от 60 и 30% от 40.
	checkValues(t, r, map[string]float64{"EnergyShieldRecoupPct": 82, "PhysicalEnergyShieldRecoupPct": 20, "ElementalEnergyShieldRecoupPct": 30, "ManaRecoupPct": 4})
	p := defenceSeries{life: 300, shield: 200}
	p.take(s)
	p.recover(4, s)
	if p.shield != 153 || p.life != 300 || s["LifeRecouped"] != 0 {
		t.Fatal("Полное здоровье не должно мешать восполнению щита", p, s)
	}
	p.recover(8, s)
	if p.shield != 200 || s["EnergyShieldRecouped"] != 100 {
		t.Fatal("Щит не должен превысить максимум", p, s)
	}
}

func TestSacrosanctumConditional(t *testing.T) {
	s := map[string]float64{"LifeUnreserved": 300, "EnergyShield": 200, "LifeRecoupAlsoEnergyShield": 1, "ManaUnreserved": 200}
	p := defenceSeries{life: 100}
	p.conditionalRecoup(s, 8, 40, "Life")
	p.conditionalRecoup(s, 8, 20, "Mana")
	p.recover(4, s)
	if p.shield != 20 || p.life != 120 || p.mana != 10 {
		t.Fatal("Мана не должна восполнять щит", p, s)
	}
}
