package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"

	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type linkedHit struct {
	detonateMore                             float64
	extraPhysical, extraLightning, extraFire float64
	sequence                                 float64
	buildup, magnitude                       float64
	opening, maimed                          bool
	frozen, detonated, ambush, chilled       bool
	lucky, extraCold, recent                 float64
}

var damageElements = []string{"Physical", "Cold", "Fire", "Lightning", "Chaos"}

func (h linkedHit) ranges(d native.SkillDamage, p clientmeta.Part) map[string]float64 {
	return h.attackRanges(d, p, 0)
}

// Множитель из таблицы GGG задан в десятитысячных долях. Округляем
// каждую границу до усреднения, учёта удачи и критических ударов.
func attackBounds(lo, hi, coefficient float64) (float64, float64) {
	return math.Round(lo * coefficient / 10000), math.Round(hi * coefficient / 10000)
}

func (h linkedHit) attackRanges(d native.SkillDamage, p clientmeta.Part, coefficient float64) map[string]float64 {
	v := map[string]float64{}
	for _, element := range damageElements {
		lo, hi := addedRange(d.Mods, strings.ToLower(element))
		if element == "Physical" {
			lo += d.Stats["WeaponPhysicalMin"]
			hi += d.Stats["WeaponPhysicalMax"]
			// Основная атака уже записала диапазон оружия с конверсией в
			// DamageMax.physical. Здесь берём не преобразованную базу выше
			// и применяем только множители максимального урона.
			maximum := d.Mods.Resolve("DamageMax", modifier.Scope{"physical": true})
			maximum.Base = 0
			hi = maximum.Apply(hi, modifier.Exact)
		}
		if coefficient > 0 {
			lo, hi = attackBounds(lo, hi, coefficient)
		}
		v[element] = rules.Number("linked_range", lo, hi, min(1, h.lucky+native.WeightedLuck(d.Mods, strings.ToLower(element), d.Stats["CritChance"], d.Stats["CritBonus"])))
	}
	base := v["Physical"]
	for _, element := range damageElements[1:] {
		fraction := p.Stats["active_skill_base_physical_damage_%_to_convert_to_"+strings.ToLower(element)] / 100
		amount := min(base*fraction, v["Physical"])
		v["Physical"] -= amount
		v[element] += amount
	}
	moved := v["Lightning"] * min(1, d.Mods.Resolve("LightningToCold", nil).Base/100)
	v["Cold"] += moved
	v["Lightning"] -= moved
	total := v["Physical"] + v["Cold"] + v["Fire"] + v["Lightning"] + v["Chaos"]
	gains := damageGains(d.Mods)
	chaos := gains.chaosFromElements(v["Fire"], v["Cold"], v["Lightning"])
	physical, lightning, cold := v["Physical"], v["Lightning"], v["Cold"]
	for _, name := range damageElements {
		v[name] += gains.extra(name, total, physical, lightning, cold)
	}
	v["Chaos"] += chaos
	v["Cold"] += total * h.extraCold / 100
	v["Fire"] += total * h.extraFire / 100
	v["Lightning"] += total * h.extraLightning / 100
	v["Physical"] += total * h.extraPhysical / 100
	if d.Mods.Resolve("AvatarOfFire", nil).Known {
		for _, k := range []string{"Physical", "Lightning", "Cold", "Chaos"} {
			v["Fire"] += .75 * v[k]
			v[k] = 0
		}
	}
	return v
}

func (h linkedHit) hit(d native.SkillDamage, a clientmeta.Action, p clientmeta.Part) native.SkillDamage {
	orig := d.Stats
	h.prepareHit(&d, p, orig)
	level := int(orig["LinkedLevel"])
	mult := rules.Number("linked_factor", p.Damage[level], d.Stats["CritChance"], d.Stats["CritBonus"])
	// Для малых взрывов клиента шкала своя, преобразование общее.
	conversion := p
	if p.ID == "FreezingTrapSecondaryPlayer" {
		conversion = a.Parts[0]
	}
	values := h.ranges(native.SkillDamage{Stats: orig, Mods: d.Mods}, conversion)
	for _, element := range damageElements {
		if values[element] == 0 {
			continue
		}
		scope := native.HitScope("attack", strings.ToLower(element))
		scope["attack"], scope["elementalAttack"] = true, scope["elemental"]
		scope["trap"], scope["hazard"] = orig["TrapThrow"] > 0, orig["TrapThrow"] > 0
		scope["attackArea"], scope["projectile"] = a.Has("Area"), a.Has("Projectile") || p.Has("base_is_projectile")
		scope["fireOrLightning"] = element == "Fire" || element == "Lightning"
		scope["coldOrLightning"] = element == "Cold" || element == "Lightning"
		scope["ambush"], scope["frozen"], scope["detonated"] = h.ambush, h.frozen, h.detonated
		scope["recentChill"] = h.chilled && scope["elemental"]
		bonus := d.Mods.Resolve("Damage", scope)
		bonus.Increased += h.recent
		bonus.MoreFactor *= (1 + h.sequence/100) * (1 + h.detonateMore/100)
		damage := mult * math.Max(0, bonus.Apply(values[element], modifier.Exact))
		d.Stats[element+"Average"] = damage
		d.Stats["AverageDamage"] += damage
	}
	return d
}

func (h linkedHit) prepareHit(d *native.SkillDamage, p clientmeta.Part, orig map[string]float64) {
	d.Stats = map[string]float64{}
	for _, key := range []string{"HitChance", "CritChance", "CritBonus", "ElementalFocus", "CannotFreeze", "FreezeMultiplier"} {
		d.Stats[key] = orig[key]
	}
	if h.buildup > 0 {
		v := d.Mods.Resolve("FreezeBuildup", nil)
		v.Increased += h.buildup
		d.Stats["FreezeMultiplier"] = v.Apply(1, modifier.Exact)
	}
	if h.magnitude > 0 {
		d.Mods = slices.Clone(d.Mods)
		d.Mods.Add("ShockMagnitude", modifier.Increase, h.magnitude, "trap.order")
		d.Mods.Add("ChillMagnitude", modifier.Increase, h.magnitude, "trap.order")
	}
	if pct := p.Stats["active_skill_ignite_chance_+%_final"]; pct != 0 {
		d.Mods = slices.Clone(d.Mods)
		d.Mods.Add("IgniteChance", modifier.More, pct, p.ID)
	}
	if h.maimed && orig["MaimScale"] > 0 {
		d.Stats["HitChance"] = orig["MaimedHitChance"]
	}
	if h.opening && orig["OpeningHitChance"] > 0 {
		d.Stats["HitChance"] = orig["OpeningHitChance"]
		d.Stats["CritChance"] = orig["OpeningCritChance"]
	}
	d.Target.HitsPerUse = 1
	if h.frozen {
		d.Stats["FrozenTarget"] = 1
	}

}
