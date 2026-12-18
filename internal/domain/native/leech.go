package native

import (
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Scaled сохраняет исходные показатели умения для самостоятельного DPS.
// Отдельная копия нужна лишь для усиленного применения в ротации.
func (d SkillDamage) Scaled(factor float64) SkillDamage {
	if factor == 1 {
		return d
	}
	d.Stats = maps.Clone(d.Stats)
	for _, key := range hitTypes {
		d.Stats[key+"Average"] *= factor
	}
	d.Stats["AverageDamage"] *= factor
	d.fixedPhysical *= factor
	d.Stats["DotDPS"] *= factor
	return d
}

// WithCritical заменяет только средний урон попадания и сохраняет
// самостоятельный постепенный урон и уже добавленный плоский урон.
func (d SkillDamage) WithCritical(chance, bonus float64) SkillDamage {
	old := 1 + d.Stats["CritChance"]*d.Stats["CritBonus"]/10000
	factor := (1 + chance*bonus/10000) / old
	d.Stats = maps.Clone(d.Stats)
	for _, key := range hitTypes {
		d.Stats[key+"Average"] *= factor
	}
	d.Stats["PhysicalAverage"] += d.fixedPhysical * (1 - factor)
	d.Stats["AverageDamage"] = (d.Stats["AverageDamage"]-d.fixedPhysical)*factor + d.fixedPhysical
	d.Stats["CritChance"], d.Stats["CritBonus"] = chance, bonus
	return d
}

type LeechSource struct {
	All, Physical, Amount, Speed        float64
	Elemental, IncludeElemental, Retain bool
	IncludeFire                         bool
}

func (d SkillDamage) LeechSource(name string, extra float64, attack, spell bool) LeechSource {
	base := func(key string) float64 { return d.Mods.Resolve(key, nil).Base }
	v := LeechSource{All: extra + base(name+"Leech"), Amount: d.scale(name+"LeechAmount", 1), Speed: d.scale(name+"LeechSpeed", 1)}
	if attack {
		v.Physical = base("Physical" + name + "Leech")
	}
	if spell {
		v.All += base("Spell" + name + "Leech")
	}
	if name == "Life" {
		v.Amount *= d.Mods.Resolve("LifeRecovery", nil).Apply(1, modifier.Exact)
	} else if name == "Mana" {
		v.Amount *= d.Mods.Resolve("ManaRecovery", nil).Apply(1, modifier.Exact)
	}
	v.IncludeFire = name == "Life" && base("FireLifeLeech") > 0
	v.IncludeElemental = name == "Life" && base("ElementalLifeLeech") > 0
	v.Elemental = name == "Mana" && base("ElementalManaLeech") > 0
	v.Retain = name == "Life" && base("RetainLifeLeech") > 0
	return v
}

// LeechHit ограничивает суммарный урон одного попадания, сохраняя доли
// типов. Несколько совпадающих попаданий дают один действующий эффект.
func (d SkillDamage) LeechHit(v LeechSource, resistance float64) float64 {
	if v.All+v.Physical == 0 {
		return 0
	}
	crit, bonus := d.Stats["CritChance"]/100, d.Stats["CritBonus"]/100
	normal := 1 / (1 + crit*bonus)
	hit := (1-crit)*d.leechPart(v, normal) + crit*d.leechPart(v, normal*(1+bonus))
	chance := 1 - math.Pow(1-d.hitProbability(), d.applicationRate(1))
	return hit * chance / 100 * v.Amount * (1 - resistance/100)
}

// Для каждого исхода отдельно проверяем предел похищения и доли типов.
func (d SkillDamage) leechPart(v LeechSource, scale float64) float64 {
	mult := 1.0
	if d.Target.Shocked {
		mult += clientmeta.Ailments().ShockPct / 100
	}
	physical := d.Target.physicalAfterReduction((d.Stats["PhysicalAverage"]-d.fixedPhysical)*scale+d.fixedPhysical) * (mult + d.Target.PhysicalTakenPct()/100)
	var elemental, fire float64
	for _, element := range []string{"Fire", "Cold", "Lightning"} {
		amount := d.Stats[element+"Average"] * scale * d.mitigation(element, true) * (mult + d.Target.BreakTakenPct(element)/100)
		elemental += amount
		if element == "Fire" {
			fire = amount
		}
	}
	total := physical + elemental + d.Stats["ChaosAverage"]*scale*d.mitigation("Chaos", true)*(mult+d.Target.BreakTakenPct("Chaos")/100)
	if total <= 0 {
		return 0
	}
	eligible := physical
	if d.Mods.Resolve("ChaosLeech", nil).Known {
		eligible = total - elemental
	}
	if v.IncludeElemental {
		eligible += elemental
	} else if v.IncludeFire {
		eligible += fire
	}
	if v.Elemental {
		eligible = elemental
	}
	return min(clientmeta.Recovery().LeechCap, total) * (v.All + v.Physical*eligible/total)
}
