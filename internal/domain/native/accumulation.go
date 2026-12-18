package native

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Дополнительное участие в состоянии не меняет тип и урон попадания.
func (d SkillDamage) chaosFor(name string) float64 {
	chaos := d.Stats["ChaosAverage"]
	if chaos <= 0 {
		return 0
	}
	if d.Mods.Resolve("Chaos"+name, nil).Known {
		return chaos
	}
	if d.Mods.Resolve("Unravelling", nil).Known {
		return chaos / 3
	}
	return 0
}

func (d SkillDamage) IgniteBase() float64 {
	base := d.Stats["FireAverage"] + d.chaosFor("Ignite")
	if d.Mods.Resolve("FireSpellChaos", nil).Known {
		base = d.Stats["ChaosAverage"]
	}
	if d.Stats["ColdAverage"] > 0 && d.Mods.Resolve("ColdIgnite", nil).Known {
		base += d.Stats["ColdAverage"]
	}
	return base + d.Stats["UnboundIgnite"]
}

func (d SkillDamage) ShockBase() float64 {
	if d.Mods.Resolve("AllShock", nil).Known {
		var sum float64
		for _, element := range hitTypes {
			if element != "Lightning" || !d.Mods.Resolve("NoLightningShock", nil).Known {
				sum += d.Stats[element+"Average"]
			}
		}
		return sum
	}
	if d.Mods.Resolve("NoLightningShock", nil).Known {
		return d.chaosFor("Shock") + d.Stats["UnboundShock"]
	}
	return d.Stats["LightningAverage"] + d.chaosFor("Shock") + d.Stats["UnboundShock"]
}

// FireStack возвращает ожидаемый прирост горючести за одну попытку,
// в процентных пунктах. Указанный итоговый шанс не меняет источник огня.
func (d SkillDamage) FireStack() float64 {
	if d.Target.Threshold <= 0 || d.IgniteBase() <= 0 || d.Mods.Resolve("CannotIgnite", nil).Known {
		return 0
	}
	base := 100 * d.IgniteBase() / (d.Target.Threshold * clientmeta.Ailments().FlammabilityStep)
	return d.scale("IgniteChance", base) * d.hitProbability()
}

func (d SkillDamage) withStacks(rate float64, out map[string]float64) SkillDamage {
	delta := d.FireStack()
	if delta == 0 {
		return d
	}
	seconds := clientmeta.Ailments().FlammabilitySeconds
	if d.PriorFlammability == nil {
		prior := max(0, rate*seconds-1) * delta
		d.PriorFlammability = &prior
	}
	if out != nil {
		out["FlammabilityPerAttempt"] = delta
		out["FlammabilityPct"] = percent(*d.PriorFlammability + delta)
		out["FlammabilitySeconds"] = seconds
	}
	return d
}

// События за одно применение. Для критов и поджога раздельно
// учитываем долю порога цели и вероятность соответствующего события.
type Events struct{ Critical, Ignite, Shock float64 }

func (d SkillDamage) Events(prior float64) Events {
	rules := clientmeta.Ailments()
	n := d.applicationRate(1)
	d.PriorFlammability = &prior
	shock := d.effect("Shock", d.ShockBase(), rules.ShockSeconds, rules.ShockStep)
	e := Events{Shock: n * (shock.normalChance + shock.criticalChance)}
	if d.Target.Threshold <= 0 {
		return e
	}
	crit := d.Stats["CritChance"] / 100
	bonus := d.Stats["CritBonus"] / 100
	criticalHit := d.Stats["AverageDamage"] * (1 + bonus) / (1 + crit*bonus)
	e.Critical = n * d.hitProbability() * crit * criticalHit / d.Target.Threshold
	a := d.effect("Ignite", d.IgniteBase(), rules.IgniteSeconds, rules.FlammabilityStep)
	fire := a.normal*a.normalChance + a.critical*a.criticalChance
	e.Ignite = n * fire * a.magnitude * a.seconds * rules.IgnitePct / 100 / d.Target.Threshold
	return e
}

// ColdBuildup оценивает вклад всех попаданий одного применения.
func (d SkillDamage) ColdBuildup() float64 {
	if d.Stats["UnboundFreeze"] > 0 {
		var total float64
		for _, name := range hitTypes {
			total += d.Stats[name+"Average"] * d.mitigation(name, true)
		}
		return total * d.applicationRate(1) * d.hitProbability()
	}
	base := d.Stats["ColdAverage"] * d.mitigation("Cold", true)
	if d.Mods.Resolve("PhysicalFreeze", nil).Base > 0 {
		base += d.Stats["PhysicalAverage"] * d.mitigation("Physical", true)
	}
	if chaos := d.chaosFor("Freeze"); chaos > 0 {
		base += chaos * d.mitigation("Chaos", true)
	}
	return base * d.applicationRate(1) * d.hitProbability()
}

// LightningBuildup применяет сопротивление и шанс попадания один раз.
func (d SkillDamage) LightningBuildup() float64 {
	return d.Stats["LightningAverage"] * d.applicationRate(1) * d.hitProbability() * d.mitigation("Lightning", true)
}

// IgniteWindow учитывает меткость и вероятность критического удара.
// В этом окне поджог служит условием следующего действия.
func (d SkillDamage) IgniteWindow(prior float64) (float64, float64) {
	data := clientmeta.Ailments()
	d.PriorFlammability = &prior
	a := d.effect("Ignite", d.IgniteBase(), data.IgniteSeconds, data.FlammabilityStep)
	return d.applicationWindow(a)
}

// ShockWindow использует ту же вероятность попадания и длительность шока, что и расчёт урона.
func (d SkillDamage) ShockWindow() (float64, float64) {
	data := clientmeta.Ailments()
	return d.applicationWindow(d.effect("Shock", d.ShockBase(), data.ShockSeconds, data.ShockStep))
}

func (d SkillDamage) applicationWindow(a ailment) (float64, float64) {
	chance := min(1.0, max(0.0, a.normalChance+a.criticalChance))
	return 1 - math.Pow(1-chance, d.applicationRate(1)), a.seconds
}

// ChaosOnHit исключает промахи. Вероятность уже учтена счётчиком попаданий.
func (d SkillDamage) ChaosOnHit() float64 {
	return d.Stats["ChaosAverage"] * d.mitigation("Chaos", true) * (1 + d.Mods.Resolve("ChaosTaken", nil).Base/100)
}

// FireOnHit возвращает урон для эффектов от попадания огнём после сопротивления.
func (d SkillDamage) FireOnHit() float64 {
	return d.Stats["FireAverage"] * d.mitigation("Fire", true)
}
