package native

import "github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"

// ArmourEffects запоминает свойства источника полного разрушения.
// Эффект плавки сохраняется и при восстановлении брони.
type ArmourEffects struct {
	Cold, Lightning, Crushed bool
	SmeltingPct              float64
}

// Увеличение получаемого урона складывается с шоком. Оно не меняет
// величину удара, по которой считаются броня, яд и кровотечение.
func (t Target) PhysicalTakenPct() float64 {
	return t.fullBreakPct() + t.BreakEffects.SmeltingPct
}

func (t Target) fullBreakPct() float64 {
	if !t.BrokenArmour {
		return 0
	}
	rules := clientmeta.Hazards()
	pct := rules.BrokenArmourPct
	if t.SunderedArmour {
		pct += rules.SunderedArmourPct
	}
	return pct * max(0, 1+t.ArmourBreakEffectPct/100)
}

// Защита и внешний шок уже учтены. Шанс попадания применяется
// к числу успехов, а не к величине отдельного успешного удара.
func (d SkillDamage) DamageOnHit() float64 {
	damage := d.hits(1)
	if d.Target.Shocked {
		damage *= 1 + clientmeta.Ailments().ShockPct/100
	}
	return damage + d.breakBonus()
}

func (d SkillDamage) ExpectedHits() float64 {
	return d.applicationRate(1) * d.hitProbability()
}

func (t Target) physicalAfterReduction(hit float64) float64 {
	value := t.reducedPhysical(hit)
	if t.BreakEffects.Crushed {
		// KeywordPopups, Crushed. Уменьшение может стать отрицательным.
		value += hit * .15
	}
	return value
}

func (t Target) reducedPhysical(hit float64) float64 {
	if pct, ok := t.Resist["Physical"]; ok {
		return hit * (1 - pct/100)
	}
	if t.Armour < 0 {
		return hit * (1 + physicalReduction(-t.Armour, hit, clientmeta.Combat().MonsterPhysicalCap)/100)
	}
	if t.BrokenArmour || t.Armour == 0 {
		return hit
	}
	reduction := physicalReduction(t.Armour, hit, clientmeta.Combat().MonsterPhysicalCap)
	return hit * (1 - reduction/100)
}

// Усредняем после защиты. Два обычных удара и один вдвое более
// сильный удар при одинаковом суммарном уроне по-разному проходят броню.
func (t Target) PhysicalHit(average, critChance, critBonus float64) float64 {
	return t.averagePhysical(average, critChance, critBonus, 0)
}

func (t Target) averagePhysical(average, critChance, critBonus, fixed float64) float64 {
	_, manual := t.Resist["Physical"]
	if manual || t.Armour <= 0 || t.BrokenArmour || critChance <= 0 || critChance >= 100 || critBonus == 0 {
		return t.physicalAfterReduction(average)
	}
	chance, bonus := critChance/100, critBonus/100
	normal := (average - fixed) / (1 + chance*bonus)
	return t.physicalAfterReduction(normal+fixed)*(1-chance) + t.physicalAfterReduction(normal*(1+bonus)+fixed)*chance
}

// Извлечённый прокол и бонус разбитой стойки не получают крит повторно.
func (d *SkillDamage) AddFixedPhysical(amount float64) {
	d.fixedPhysical += amount
	d.Stats["PhysicalAverage"] += amount
	d.Stats["AverageDamage"] += amount
}

func (d SkillDamage) physicalHit() float64 {
	hit := d.Stats["PhysicalAverage"]
	if hit <= 0 {
		return 0
	}
	target := d.Target
	if d.Mods.Resolve("OpeningCrush", nil).Known {
		target.BreakEffects.Crushed = true
	}
	reduced := target.averagePhysical(hit, d.Stats["CritChance"], d.Stats["CritBonus"], d.fixedPhysical)
	chance := percent(d.Mods.Resolve("IgnorePhysicalChance", nil).Base) / 100
	return reduced + (hit-reduced)*chance
}

// Потери вычисляются до умножения на частоту попаданий.
func (d SkillDamage) PhysicalLoss(uses float64) float64 {
	if d.Target.Armour == 0 {
		return 0
	}
	return (d.Stats["PhysicalAverage"] - d.physicalHit()) * d.applicationRate(uses) * d.hitProbability()
}

func (t Target) BreakTakenPct(element string) float64 {
	if element == "Physical" {
		return t.PhysicalTakenPct()
	}
	if t.ArmourBreakAll || element == "Fire" && t.ArmourBreakFire ||
		element == "Cold" && t.BreakEffects.Cold || element == "Lightning" && t.BreakEffects.Lightning {
		return t.fullBreakPct()
	}
	return 0
}

// BreakParts разделяет добавку по типам урона в момент попадания.
// Перенос эффекта на стихии зависит от того, кто разрушил броню.
func (d SkillDamage) BreakParts() HitParts {
	var bonus HitParts
	if !d.Target.BrokenArmour && d.Target.BreakEffects.SmeltingPct == 0 {
		return bonus
	}
	for element, amount := range d.hitParts().ByType {
		bonus.Add(element, amount*d.Target.BreakTakenPct(element)/100)
	}
	return bonus
}

func (d SkillDamage) breakBonus() float64 {
	return d.BreakParts().Total()
}

// DirectHits даёт ожидаемый урон прямых попаданий одного применения
// после защиты, до шока и других общих множителей ротации.
func (d SkillDamage) DirectHits() float64 { return d.hits(d.ExpectedHits()) }
