package engine

import (
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type basicLoadout struct{ main, other string }

var basicLoadouts = map[string]basicLoadout{
	"unarmed":        {},
	"claw":           {"/Claws/", ""},
	"flail":          {"/Flails/", ""},
	"two_hand_axe":   {"/TwoHandAxes/", ""},
	"one_hand_sword": {"/OneHandSwords/", ""},
	"two_hand_sword": {"/TwoHandSwords/", ""},
	"sword_shield":   {"/OneHandSwords/", "/Shields/"},
	"off_hand_spear": {"", "/OneHandSpears/"},
	"dual_sword":     {"/OneHandSwords/", "/OneHandSwords/"},
	"dual_dagger":    {"/Daggers/", "/Daggers/"},
	"dual_mace":      {"/OneHandMaces/", "/OneHandMaces/"},
	"dual_axe":       {"/OneHandAxes/", "/OneHandAxes/"},
	"dual_claw":      {"/Claws/", "/Claws/"},
}

func (b basicLoadout) paired() bool { return b.main != "" && b.main == b.other }

func (b basicLoadout) matches(main, off equipment) bool {
	if b.main == "" && b.other == "" {
		return main.name == "" && off.weapon == nil && !off.unverified
	}
	if b.main != "" && !basicWeapon(main, b.main) {
		return false
	}
	return b.accepts(off)
}

func (b basicLoadout) accepts(off equipment) bool {
	switch b.other {
	case "":
		if off.name == "" {
			return true
		}
		return (b.main == "/Claws/" || b.main == "/Flails/") && !off.unverified && strings.Contains(off.definition.ID, "/Shields/")
	case "/Shields/":
		return !off.unverified && strings.Contains(off.definition.ID, b.other)
	default:
		return basicWeapon(off, b.other)
	}
}

func basicWeapon(e equipment, kind string) bool {
	return !e.unverified && e.weapon != nil && strings.Contains(e.definition.ID, kind)
}

func (b basicLoadout) hit(m build.Model, r *calculation.Result, source string, g build.Gem, a clientmeta.Attack, main, off equipment) string {
	if !b.matches(main, off) || r.Modifiers.Resolve("RequiresBow", nil).Known {
		warn(r, source, "Проверьте руки активного набора. Для обычной атаки требуется "+weaponNames[a.Weapon]+".")
		return ""
	}
	w, item := main.weapon, "weapon."+main.definition.ID
	switch {
	case a.Weapon == "unarmed":
		hand, ok := unarmedBase(m, r, g.Level)
		if !ok {
			warn(r, source, "Для этого класса нет данных об ударе без оружия.")
			return ""
		}
		if isPalmSkill(g.ID) {
			// AttackCritChance частей CracklingPalmBoltPlayer и GelidPalmBoltPlayer.
			hand.Crit = 15
		}
		w, item = &hand, "character.unarmed"
	case a.Weapon == "off_hand_spear":
		w, item = off.weapon, "weapon."+off.definition.ID
		basicLocalDamage(r, true)
	case b.paired():
		recordOffHand(r.Stats, *main.weapon, *off.weapon)
		basicLocalDamage(r, false)
	}
	r.Stats["WeaponPhysicalMin"], r.Stats["WeaponPhysicalMax"], r.Stats["WeaponSpeed"] = w.Min, w.Max, w.Speed
	attackHit(r, *w, source, item, g, a)
	return "physical"
}

func recordOffHand(s map[string]float64, main, other weaponStats) {
	s["MainHandCrit"] = main.Crit
	s["OffHandCrit"], s["OffHandSpeed"] = other.Crit, other.Speed
	s["OffHandPhysicalMin"], s["OffHandPhysicalMax"] = other.Min, other.Max
}

// Локальные прибавки одной руки не действуют на другую. Общие
// прибавки к атакам остаются в обоих расчётах без удвоения.
func basicLocalDamage(r *calculation.Result, off bool) {
	mods := slices.Clone(r.Modifiers)
	r.Modifiers = mods[:0]
	for _, v := range mods {
		if strings.HasSuffix(v.Source, ".weaponLocal") {
			other := strings.Contains(v.Source, ".Weapon 2")
			sign := -1.
			if other {
				sign = 1
			}
			r.Stats["OffHandDelta"+v.Stat] += sign * v.Value
			if other != off {
				continue
			}
		}
		r.Modifiers = append(r.Modifiers, v)
	}
}

func applyHandElements(mods *modifier.List, s map[string]float64) float64 {
	added := s["AddedAttackDamage"]
	for _, element := range []string{"fire", "cold", "lightning", "chaos"} {
		for _, side := range []string{"Min.", "Max."} {
			key := side + element
			if delta := s["OffHandDeltaAdded"+key]; delta != 0 {
				mods.Add("Damage"+key, modifier.Base, delta, "blade.offHand")
				mods.Add("Added"+key, modifier.Base, delta, "blade.offHand")
				added += delta / 2
			}
		}
	}
	return added
}
