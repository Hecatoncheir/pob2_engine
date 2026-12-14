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
	d.Stats["DotDPS"] *= factor
	return d
}

type LeechSource struct {
	All, Physical, Amount, Speed float64
	Elemental, Retain            bool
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
	}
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
	total := d.hits(1)
	if total <= 0 {
		return 0
	}
	eligible := d.Stats["PhysicalAverage"] * d.mitigation("Physical", true)
	if v.Elemental {
		eligible = max(0, total-eligible-d.Stats["ChaosAverage"]*d.mitigation("Chaos", true))
	}
	percent := v.All + v.Physical*eligible/total
	if d.Target.Shocked {
		total *= 1 + clientmeta.Ailments().ShockPct/100
	}
	// Крит и обычное попадание могут находиться по разные стороны предела.
	crit, bonus := d.Stats["CritChance"]/100, d.Stats["CritBonus"]/100
	normal := total / (1 + crit*bonus)
	cap := clientmeta.Recovery().LeechCap
	hit := (1-crit)*min(cap, normal) + crit*min(cap, normal*(1+bonus))
	chance := 1 - math.Pow(1-d.hitProbability(), d.applicationRate(1))
	return hit * chance * percent / 100 * v.Amount * (1 - resistance/100)
}
