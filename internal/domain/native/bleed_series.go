package native

import (
	"cmp"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Для разных частей одной атаки длительность и сила кровотечения различны.
// Выбираем самое сильное ещё действующее кровотечение с учётом промахов.
type BleedSeries struct {
	active                     []bleedRoll
	last, total, activeSeconds float64
	groups                     map[int]float64
}
type bleedRoll struct {
	end, strength, chance, maximum float64
	group                          int
}

func (b *BleedSeries) Add(d SkillDamage, at, guaranteed, more float64) {
	b.AddFrom(d, at, guaranteed, more, 0)
}

func (b *BleedSeries) AddFrom(d SkillDamage, at, guaranteed, more float64, group int) {
	if d.Mods.Resolve("WitherHitsOnly", nil).Known || d.Mods.Resolve("CannotBleed", nil).Known {
		return
	}
	rules := clientmeta.Ailments()
	a := d.bleed(d.bleedBase(), rules.BleedSeconds)
	if a.seconds <= 0 {
		return
	}
	b.advance(at)
	b.aggravate(d.hitProbability() * percent(d.Mods.Resolve("AggravateOnAttack", nil).Base) / 100)
	strength := a.magnitude * rules.BleedPct / 100 * (1 + more/100)
	aggravated := percent(d.Mods.Resolve("AggravateOnInflict", nil).Base) / 100
	if d.Target.Moving || d.Target.Aggravated || d.Mods.Resolve("CrimsonAssault", nil).Known {
		aggravated = 1
	}
	if guaranteed > 0 {
		crit := percent(d.Stats["CritChance"]) / 100
		hit := d.hitProbability() * min(1, guaranteed/100)
		a.normalChance = hit * (1 - crit)
		a.criticalChance = hit * crit
	}
	end := at + a.seconds
	high := strength * (1 + rules.MovingBonus/100)
	b.outcomes([]bleedRoll{
		{end, a.normal * strength, a.normalChance * (1 - aggravated), a.normal * high, group},
		{end, a.normal * high, a.normalChance * aggravated, a.normal * high, group},
		{end, a.critical * strength, a.criticalChance * (1 - aggravated), a.critical * high, group},
		{end, a.critical * high, a.criticalChance * aggravated, a.critical * high, group},
	})
}

func stronger(x, y bleedRoll) int { return cmp.Compare(y.strength, x.strength) }

// Исходы одного удара взаимоисключающие. Для каждого более слабого варианта
// храним вероятность при условии, что ни один более сильный не выпал.
// Тогда при слиянии серий достаточно одного прохода по убыванию силы.
func (b *BleedSeries) outcomes(rolls []bleedRoll) {
	slices.SortFunc(rolls, stronger)
	left := 1.
	for _, v := range rolls {
		if v.chance <= 0 || v.strength <= 0 || left <= 0 {
			continue
		}
		chance := min(1, v.chance/left)
		left -= v.chance
		v.chance = chance
		i, _ := slices.BinarySearchFunc(b.active, v, stronger)
		b.active = slices.Insert(b.active, i, v)
	}
}

func (b *BleedSeries) advance(to float64) {
	for b.last < to && len(b.active) > 0 {
		next, none, dps := b.window(to)
		b.activeSeconds += (1 - none) * (next - b.last)
		b.total += dps * (next - b.last)
		if b.groups != nil {
			b.attribute(next - b.last)
		}
		b.last = next
		b.active = slices.DeleteFunc(b.active, func(v bleedRoll) bool { return v.end <= next })
	}
	b.last = to
}

func (b *BleedSeries) attribute(seconds float64) {
	left := 1.
	for _, v := range b.active {
		b.groups[v.group] += v.strength * v.chance * left * seconds
		left *= 1 - v.chance
	}
}

func (b *BleedSeries) TrackGroups() { b.groups = make(map[int]float64) }

func (b *BleedSeries) GroupDamage() map[int]float64 { return b.groups }

func (b *BleedSeries) Consume(now float64) {
	b.advance(now)
	b.active = b.active[:0]
}

func (b *BleedSeries) Damage(now float64) float64 {
	b.advance(now)
	return b.total
}

func (b *BleedSeries) window(stop float64) (next, none, dps float64) {
	next, none = stop, 1
	for _, v := range b.active {
		dps += v.strength * v.chance * none
		none *= 1 - v.chance
		next = min(next, v.end)
	}
	return
}

// Window возвращает ожидаемый урон в секунду до ближайшего истечения кровотечения.
func (b *BleedSeries) Window(now, stop float64) (float64, float64) {
	b.advance(now)
	end, _, rate := b.window(stop)
	return rate, end
}

func (b *BleedSeries) Mean(seconds float64) float64 {
	if seconds <= 0 {
		return 0
	}
	b.advance(seconds)
	return b.total / seconds
}

// ActiveFraction учитывает реальное время контактов и промахи в серии.
func (b *BleedSeries) ActiveFraction(seconds float64) float64 {
	if seconds <= 0 {
		return 0
	}
	b.advance(seconds)
	return min(1, b.activeSeconds/seconds)
}

// BleedUptime используется для групп с равномерным темпом попаданий.
func (d SkillDamage) BleedUptime(rate float64) float64 {
	a := d.bleed(d.Stats["PhysicalAverage"], clientmeta.Ailments().BleedSeconds)
	return expectedStacks(d.applicationRate(rate)*a.seconds, a.normalChance+a.criticalChance, 1)
}

func (d SkillDamage) PhysicalHits(rate float64) float64 {
	return d.physicalHit() * d.applicationRate(rate) * d.hitProbability()
}

// ExpectedBleeds считает наложения, включая обновления. Время действия и
// выбор сильнейшего кровотечения не ограничивают число созданных осколков.
func (d SkillDamage) ExpectedBleeds(chance float64) float64 {
	if d.Mods.Resolve("WitherHitsOnly", nil).Known || d.Mods.Resolve("CannotBleed", nil).Known {
		return 0
	}
	a := d.bleed(d.bleedBase(), clientmeta.Ailments().BleedSeconds)
	if a.seconds <= 0 {
		return 0
	}
	if chance > 0 {
		return d.ExpectedHits() * min(1, chance/100)
	}
	return d.applicationRate(1) * (a.normalChance + a.criticalChance)
}

func (d SkillDamage) bleedBase() float64 {
	base := d.Stats["PhysicalAverage"]
	if d.Mods.Resolve("ElementalBleed", nil).Known {
		return base + d.Stats["FireAverage"] + d.Stats["LightningAverage"] + d.Stats["ColdAverage"]
	}
	if d.Mods.Resolve("ColdBleed", nil).Known {
		base += d.Stats["ColdAverage"]
	}
	return base
}

// Серия уже продвинута до текущего попадания. Усугубление меняет
// оставшийся урон старых кровотечений, не продлевая их действие.
func (b *BleedSeries) aggravate(chance float64) {
	if chance <= 0 {
		return
	}
	for i := range b.active {
		v := &b.active[i]
		v.strength += max(0, v.maximum-v.strength) * chance
	}
	slices.SortStableFunc(b.active, stronger)
}
