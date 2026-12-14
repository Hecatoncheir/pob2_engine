package native

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Имена слева соответствуют свойствам, которые извлекает tool/native_tree.py.
var treeEffects = map[string]struct{ stat, kind string }{
	"fireResist":          {"FireResist", modifier.Base},
	"coldResist":          {"ColdResist", modifier.Base},
	"lightningResist":     {"LightningResist", modifier.Base},
	"chaosResist":         {"ChaosResist", modifier.Base},
	"coldResistMax":       {"ColdResistMax", modifier.Base},
	"lightningResistMax":  {"LightningResistMax", modifier.Base},
	"chaosResistMax":      {"ChaosResistMax", modifier.Base},
	"chaosResistMore":     {"ChaosResist", modifier.More},
	"armourMore":          {"Armour", modifier.More},
	"evasionMore":         {"Evasion", modifier.More},
	"passiveBonus":        {"PassiveBonus", modifier.Base},
	"weaponConverted":     {"WeaponConverted", modifier.Base},
	"heraldEfficiency":    {"SpiritEfficiency.Herald", modifier.Increase},
	"minionEfficiency":    {"SpiritEfficiency.Minion", modifier.Increase},
	"otherEfficiency":     {"SpiritEfficiency.NonMinion", modifier.Increase},
	"companionEfficiency": {"SpiritEfficiency.Companion", modifier.Increase},
	"metaEfficiency":      {"SpiritEfficiency.Meta", modifier.Increase},
	"life":                {"LifeBonus", modifier.Base},
	"mana":                {"ManaBonus", modifier.Base},
	"spirit":              {"SpiritBonus", modifier.Base},
	"lifePct":             {"Life", modifier.Increase},
	"manaPct":             {"Mana", modifier.Increase},
	"spiritPct":           {"Spirit", modifier.Increase},
	"lifeMore":            {"Life", modifier.More},
	"manaMore":            {"Mana", modifier.More},
	"spiritEfficiency":    {"SpiritEfficiency", modifier.Increase},
	"lifeReservedPct":     {"LifeReservedPct", modifier.Base},
	"manaPerLife":         {"ManaPerLife", modifier.Base},
	"spiritPerLife":       {"SpiritPerLife", modifier.Base},
	"lifeOverride":        {"LifeOverride", modifier.Base},
	"manaOverride":        {"ManaOverride", modifier.Base},
	"spiritOverride":      {"SpiritOverride", modifier.Base},
	"strength":            {"Str", modifier.Base},
	"dexterity":           {"Dex", modifier.Base},
	"intelligence":        {"Int", modifier.Base},
	"armour":              {"Armour", modifier.Base},
	"evasion":             {"Evasion", modifier.Base},
	"energyShield":        {"EnergyShield", modifier.Base},
	"armourPct":           {"Armour", modifier.Increase},
	"evasionPct":          {"Evasion", modifier.Increase},
	"energyShieldPct":     {"EnergyShield", modifier.Increase},
	"stunPct":             {"StunBuildup", modifier.Increase},
	"regenPct":            {"LifeRegenPct", modifier.Base},
	"damage":              {"Damage", modifier.Increase},
	"melee":               {"Damage.melee", modifier.Increase},
	"attack":              {"Damage.attack", modifier.Increase},
	"projectile":          {"Damage.projectile", modifier.Increase},
	"spell":               {"Damage.spell", modifier.Increase},
	"physical":            {"Damage.physical", modifier.Increase},
	"cold":                {"Damage.cold", modifier.Increase},
	"fire":                {"Damage.fire", modifier.Increase},
	"lightning":           {"Damage.lightning", modifier.Increase},
	"chaos":               {"Damage.chaos", modifier.Increase},
	"elemental":           {"Damage.elemental", modifier.Increase},
	"skillSpeed":          {"Speed", modifier.Increase},
	"attackSpeed":         {"Speed.attack", modifier.Increase},
	"critBonus":           {"CritBonus", modifier.Increase},
	"spellCritBonus":      {"CritBonus.spell", modifier.Increase},
	"attackCritBonus":     {"CritBonus.attack", modifier.Increase},
	"critChance":          {"CritChance", modifier.Increase},
	"spellCritChance":     {"CritChance.spell", modifier.Increase},
	"castSpeed":           {"Speed.spell", modifier.Increase},
}

func (r *Result) addProperties(n Node) {
	source := fmt.Sprintf("tree.%d", n.Position)
	for _, key := range slices.Sorted(maps.Keys(n.Stats)) {
		value := n.Stats[key]
		if key == "choice" {
			key = n.Attribute
		}
		if key == "" {
			continue
		}
		effect, ok := treeEffects[key]
		if !ok {
			r.Issues = append(r.Issues, fmt.Sprintf("Позиция %d — неизвестное свойство %q", n.Position, key))
			continue
		}
		r.Modifiers.Add(effect.stat, effect.kind, value, source)
		r.Stats[key] += value
	}
}

func (a Attributes) modifiers(source string) modifier.List {
	var list modifier.List
	list.Add("Str", modifier.Base, a.Strength, source)
	list.Add("Dex", modifier.Base, a.Dexterity, source)
	list.Add("Int", modifier.Base, a.Intelligence, source)
	return list
}

func (b Base) modifiers() modifier.List {
	const source = "plan.base"
	list := b.Attributes.modifiers(source)
	if b.ShieldBlock > 0 {
		list.Add("ShieldBlock", modifier.Base, b.ShieldBlock, source)
	}
	list.Add("Armour", modifier.Base, b.Armour, source)
	list.Add("Evasion", modifier.Base, b.Evasion, source)
	list.Add("EnergyShield", modifier.Base, b.EnergyShield, source)
	return list
}

func (r *Result) totals(extra modifier.List) {
	r.Modifiers = append(r.Modifiers, extra...)
	r.Modifiers.Add("Evasion", modifier.Base, clientmeta.Evasion(), "client.character")
	r.applySlotShield()
	if r.conditions["linkedHazard"] || r.conditions["dagger"] {
		r.hazardDefence(r.Modifiers.Resolve("Int", nil).Apply(0, modifier.Floor))
	}
	r.DefenceBase = map[string]float64{}
	for _, name := range []string{"Armour", "Evasion", "EnergyShield"} {
		r.DefenceBase[name] = r.Modifiers.Resolve(name, nil).Base
	}
	value := func(stat string) float64 { return r.Modifiers.Resolve(stat, nil).Apply(0, modifier.Exact) }
	attribute := func(stat string) float64 {
		a := r.Modifiers.Resolve(stat, nil)
		if a.Increased == 0 {
			return a.Base
		}
		return a.Apply(0, modifier.Floor)
	}
	if ratio := r.Modifiers.Resolve("ArmourFromEvasion", nil); ratio.Known {
		r.Modifiers.Add("Armour", modifier.Base, value("Evasion")*ratio.Base/100, "defence.Evasion")
	}
	r.Totals = Base{
		Attributes:   Attributes{Strength: attribute("Str"), Dexterity: attribute("Dex"), Intelligence: attribute("Int")},
		Armour:       value("Armour"),
		Evasion:      value("Evasion") + value("EvasionFromBody")*r.Modifiers.Resolve("Evasion", nil).MoreFactor,
		EnergyShield: value("EnergyShield") + value("ShieldFromSlots")*r.Modifiers.Resolve("EnergyShield", nil).MoreFactor,
	}
}

// Увеличение от конкретного слота складывается с общим увеличением,
// но применяется только к локальному значению щита этого предмета.
func (r *Result) applySlotShield() {
	for _, slot := range []string{"Helmet", "Focus"} {
		base := r.Modifiers.Resolve(slot+"BaseShield", nil).Base
		pct := r.Modifiers.Resolve(slot+"Shield", nil).Increased
		if base > 0 && pct != 0 {
			r.Modifiers.Add("ShieldFromSlots", modifier.Base, base*pct/100, "defence."+slot)
		}
	}
}
