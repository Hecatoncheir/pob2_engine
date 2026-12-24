package native

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

type SkillDamage struct {
	fixedPhysical float64
	// Для ротации с несколькими умениями задаётся общая уже накопленная горючесть.
	PriorFlammability *float64
	Target            Target
	Mods              modifier.List
	Stats             map[string]float64
	DotType           string
}

// Contribution хранит урон до общих для всех умений эффектов на цели.
type Contribution struct {
	Parts                                         HitParts
	Hits, Dot, Ignite, Poison, Bleed, Shock       float64
	BreakBonus                                    float64
	Taken, AddedWither, EntryWither, WitherEffect float64
	ChaosHitsOnly                                 float64
}

func (d SkillDamage) scale(stat string, base float64) float64 {
	return max(0, d.Mods.Resolve(stat, nil).Apply(base, modifier.Exact))
}

func (d SkillDamage) mitigation(element string, hit bool) float64 {
	resist := d.Target.Resist[element]
	if element != "Physical" {
		resist += d.Mods.Resolve("EnemyAllResist", nil).Base + d.Mods.Resolve("Enemy"+element+"Resist", nil).Base
	}
	if element == "Chaos" && d.Mods.Resolve("IgnoreChaos", nil).Known {
		resist = 0
	}
	if element == "Physical" && (!hit || d.Mods.Resolve("IgnorePhysicalReduction", nil).Known) {
		return 1
	}
	if !hit {
		return 1 - resist/100
	}
	if d.Stats["FrozenTarget"] > 0 && element != "Physical" && element != "Chaos" {
		resist = d.frozenResistance(resist)
	}
	if (element == "Fire" || element == "Lightning" || element == "Cold") && d.Mods.Resolve("Ignore"+element, nil).Known {
		return 1
	}
	normal := d.afterPenetration(element, resist)
	if element == "Physical" {
		chance := percent(d.Mods.Resolve("IgnorePhysicalChance", nil).Base) / 100
		return normal + (1-normal)*chance
	}
	if element == "Chaos" {
		return normal
	}
	p := percent(d.Mods.Resolve("InvertResistance", nil).Base) / 100
	if p == 0 {
		return normal
	}
	// Пробитие останавливается на нуле отдельно для каждого исхода.
	return normal*(1-p) + p*d.afterPenetration(element, -resist)
}
func (d SkillDamage) afterPenetration(element string, resist float64) float64 {
	if resist > 0 && element != "Physical" {
		scope := modifier.Scope{strings.ToLower(element): true, "elemental": element != "Chaos"}
		resist = max(0, resist-d.Mods.Resolve("Penetration", scope).Base)
	}
	resist = d.criticalResistance(element, resist)
	return 1 - resist/100
}

func (d SkillDamage) criticalResistance(element string, resist float64) float64 {
	ignore := resist >= 0 && element != "Physical" && element != "Chaos" && d.Mods.Resolve("CritIgnorePositive", nil).Known
	if ignore || element == "Lightning" && d.Mods.Resolve("CritIgnoreLightning", nil).Known {
		// Доля некритических попаданий в среднем уроне после пробития.
		crit, bonus := d.Stats["CritChance"]/100, d.Stats["CritBonus"]/100
		resist *= (1 - crit) / (1 + crit*bonus)
	}
	return resist
}

func (d SkillDamage) hits(rate float64) float64 {
	return d.hitParts().Total() * rate
}

// Непересекающиеся применения длительного эффекта оставляют паузы.
// Повторное применение не создаёт ещё одну копию того же эффекта.
func (d SkillDamage) ongoing(rate float64) float64 {
	if d.DotType == "" || d.Stats["DotDPS"] == 0 {
		return 0
	}
	coverage := min(1, d.Stats["Duration"]*rate)
	return d.OngoingDPS() * coverage
}

func (d SkillDamage) OngoingDPS() float64 {
	return d.Stats["DotDPS"] * d.mitigation(d.DotType, false)
}

func (d SkillDamage) applicationRate(uses float64) float64 {
	return uses * max(1, d.Target.HitsPerUse)
}

func (d SkillDamage) hitProbability() float64 {
	if v, ok := d.Stats["HitChance"]; ok {
		return v / 100
	}
	return 1
}

func (d SkillDamage) Calculate(uses float64, out map[string]float64) Contribution {
	rate := d.applicationRate(uses)
	parts := d.hitParts()
	result := Contribution{Hits: parts.Total() * (rate * d.hitProbability()), BreakBonus: d.breakBonus() * rate * d.hitProbability(), Dot: d.ongoing(uses)}
	result.Parts.AddScaled(parts, rate*d.hitProbability())
	rules := clientmeta.Ailments()
	d = d.withStacks(rate, out)
	ignite := d.effect("Ignite", d.IgniteBase(), rules.IgniteSeconds, rules.FlammabilityStep)
	poison := d.effect("Poison", d.Stats["PhysicalAverage"]+d.Stats["ChaosAverage"], rules.PoisonSeconds, 0)
	bleed := d.bleed(d.bleedBase(), rules.BleedSeconds)
	if faster := d.scale("BleedFaster", 1); faster > 1 {
		bleed.magnitude *= faster
		bleed.seconds /= faster
	}
	shock := d.effect("Shock", d.ShockBase(), rules.ShockSeconds, rules.ShockStep)
	bleedPct := rules.BleedPct
	if d.Target.Moving || d.Target.Aggravated || d.Mods.Resolve("CrimsonAssault", nil).Known {
		bleedPct *= 1 + rules.MovingBonus/100
	} else if bleed.seconds > 0 && d.Stats["AttackDamagePct"] > 0 {
		pct := d.aggravatedFraction(rate, bleed.seconds)
		if after := d.Mods.Resolve("AggravateAfter", nil).Base; after > 0 && after < bleed.seconds {
			pct = max(pct, (1-after/bleed.seconds)*d.aggravationTime(rate, bleed.seconds-after, 1))
		}
		pct += (1 - pct) * percent(d.Mods.Resolve("AggravateOnInflict", nil).Base) / 100
		bleedPct *= 1 + pct*rules.MovingBonus/100
		if pct > 0 && out != nil {
			out["AggravatedBleedPct"] = pct * 100
		}
	}
	igniteType := d.IgniteType()
	result.Ignite = ignite.damage(out, rate, rules.IgnitePct, d.mitigation(igniteType, false)*(1+d.Mods.Resolve(igniteType+"Taken", nil).Base/100))
	result.Poison = poison.damage(out, rate, rules.PoisonPct, d.mitigation("Chaos", false))
	result.Bleed = bleed.damage(out, rate, bleedPct, 1)
	d.shockEffect(shock, rate, out, &result)
	d.passiveDamage(&result, rate*d.hitProbability())
	if out != nil {
		if _, hit := d.Stats["HitDPS"]; hit {
			out["HitAttemptsPerSecond"] = rate
			out["SuccessfulHitsPerSecond"] = rate * d.hitProbability()
		}
		result.report(out, d.Target.Withered)
	}
	return result
}

func (d SkillDamage) IgniteType() string {
	if d.Mods.Resolve("FireSpellChaos", nil).Known {
		return "Chaos"
	}
	return "Fire"
}

func (d SkillDamage) bleed(base, seconds float64) ailment {
	if !d.Mods.Resolve("CrimsonAssault", nil).Known {
		return d.effect("Bleed", base, seconds, 0)
	}
	a := d.effect("Bleed", base, 1, 0)
	a.magnitude *= 1.5
	return a
}

// Средняя доля времени усугубления существующего кровотечения при
// равномерном потоке последующих попаданий этой же атакой.
func (d SkillDamage) aggravatedFraction(rate, seconds float64) float64 {
	return d.aggravationTime(rate, seconds, min(1, d.Mods.Resolve("AggravateOnAttack", nil).Base/100))
}

func (d SkillDamage) aggravationTime(rate, seconds, p float64) float64 {
	expected := rate * d.hitProbability() * seconds * p
	if expected <= 0 {
		return 0
	}
	return 1 + math.Expm1(-expected)/expected
}

func (d SkillDamage) shockEffect(shock ailment, rate float64, out map[string]float64, result *Contribution) {
	rules := clientmeta.Ailments()
	// Более сильный эффект заменяет внешний шок лишь на время действия.
	external := 0.0
	if d.Target.Shocked {
		external = rules.ShockPct
	}
	strength := d.scale("ShockMagnitude", rules.ShockPct)
	if total := shock.normalChance + shock.criticalChance; total > 0 {
		bonus := d.Mods.Resolve("CriticalNonDamaging", nil).Increased + d.Mods.Resolve("CriticalShockMagnitude", nil).Increased
		magnitude := d.Mods.Resolve("ShockMagnitude", nil)
		magnitude.Increased += bonus * shock.criticalChance / total
		strength = max(0, magnitude.Apply(rules.ShockPct, modifier.Exact))
	}
	if out != nil && d.Mods.Resolve("AllChill", nil).Known {
		out["ChillSourceDamage"] = d.Stats["AverageDamage"]
	}
	coverage := shock.uptime(out, rate)
	result.Shock = external + max(0, strength-external)*coverage
	if d.Mods.Resolve("ShockLimit", nil).Base == 2 {
		count := expectedStacks(rate*shock.seconds, shock.normalChance+shock.criticalChance, 2)
		result.Shock += strength * max(0, count-coverage)
		if out != nil {
			out["ShockStacks"] = count
		}
	}
}

func (p Contribution) Multipliers(withered float64) (float64, float64) {
	hit := 1 + (p.Shock+p.Taken)/100
	return hit, hit + p.WitheredTaken(withered)/100
}

// Заряд при входе в область присутствия возникает один раз, даже если
// в ротации несколько умений. Уже иссушённая цель его не получает.
func (p Contribution) witheredStacks(external float64) float64 {
	if external == 0 {
		external = p.EntryWither
	}
	return min(clientmeta.Ailments().WitherLimit, external+p.AddedWither)
}

func (p Contribution) WitheredTaken(external float64) float64 {
	return p.witheredStacks(external) * clientmeta.Ailments().WitherPct * max(0, 1+p.WitherEffect/100)
}

func (p Contribution) report(out map[string]float64, withered float64) {
	hit, dot := p.Multipliers(withered)
	out["ShockTakenPct"] = p.Shock
	out["WitheredTakenPct"] = p.WitheredTaken(withered)
	if p.AddedWither+p.EntryWither > 0 {
		out["ExpectedWitheredStacks"] = p.witheredStacks(withered)
	}
	out["EffectiveHitDPS"] = p.Hits*hit + p.BreakBonus + p.ChaosHitsOnly*out["WitheredTakenPct"]/100
	out["EffectiveDotDPS"] = p.Dot * dot
	out["BleedDPS"], out["PoisonDPS"], out["IgniteDPS"] = p.Bleed*dot, p.Poison*dot, p.Ignite*dot
	out["AilmentDPS"] = out["BleedDPS"] + out["PoisonDPS"] + out["IgniteDPS"]
	out["TotalDPS"] = rules.Number("combined_dps", out["EffectiveHitDPS"], out["EffectiveDotDPS"], out["AilmentDPS"])
}

// Частота наложения и сила рассчитываются отдельно для обычного и
// критического попадания. Критический урон уже включён в среднее попадание.
type ailment struct {
	locked                                         bool
	necroticChance, necroticDuration               float64
	name                                           string
	normal, critical, normalChance, criticalChance float64
	magnitude, seconds                             float64
	limit                                          int
}

func (d SkillDamage) effect(name string, average, duration, step float64) ailment {
	a := ailment{name: name, limit: 1}
	if name == "Shock" {
		if factor := d.Mods.Resolve("ShockAsDamage", nil); factor.Known {
			average = factor.Apply(average, modifier.Exact)
		}
	}
	if average <= 0 || d.Mods.Resolve("Cannot"+name, nil).Known {
		return a
	}
	if name == "Poison" {
		a.locked = d.Mods.Resolve("PoisonLock", nil).Known
		a.necroticChance = d.Mods.Resolve("NecroticChance", nil).Base / 100
		a.necroticDuration = d.Mods.Resolve("NecroticDuration", nil).Base
		a.limit += int(d.Mods.Resolve("ExtraPoison", nil).Base)
		if d.Mods.Resolve("DoublePoison", nil).Known {
			a.limit *= 2
		}
	}
	crit := d.Stats["CritChance"] / 100
	bonus := d.Stats["CritBonus"] / 100
	a.normal = rules.Number("ailment_normal", average, crit, bonus)
	a.critical = a.normal * (1 + bonus)
	a.normalChance = d.chance(name, a.normal, step) * (1 - crit) * d.hitProbability()
	a.criticalChance = d.chance(name, a.critical, step) * crit * d.hitProbability()
	a.seconds = d.scale(name+"Duration", duration)
	if name != "Shock" {
		faster := d.scale(name+"Faster", 1)
		a.magnitude = d.damaging(name, "Magnitude", 1) * faster
		d.criticalBleed(&a, name)
		if faster > 0 {
			a.seconds = d.damaging(name, "Duration", duration) / faster
		}
	}
	return a
}

func (d SkillDamage) criticalBleed(a *ailment, name string) {
	if name == "Bleed" {
		added := d.Mods.Resolve("CriticalBleed", nil).Increased
		existing := d.Mods.Resolve("BleedMagnitude", nil).Increased + d.Mods.Resolve("DamagingMagnitude", nil).Increased
		if existing > -100 {
			a.critical *= 1 + added/(100+existing)
		}
	}
}

func (d SkillDamage) chance(name string, damage, step float64) float64 {
	if chance, ok := d.Target.Chance[name]; ok {
		return chance / 100
	}
	base := 0.0
	if step > 0 && d.Target.Threshold > 0 {
		base = rules.Number("ailment_chance", damage, d.Target.Threshold, step)
	}
	chance := d.Mods.Resolve(name+"Chance", nil)
	chance.Increased += d.Mods.Resolve("AilmentChance", nil).Increased
	if name == "Shock" || name == "Ignite" {
		chance.Increased += d.Mods.Resolve("ElementalApplication", nil).Increased
	}
	value := max(0, chance.Apply(base, modifier.Exact))
	if name == "Ignite" && d.PriorFlammability != nil {
		value += *d.PriorFlammability
	}
	return percent(value) / 100
}

func (a ailment) uptime(out map[string]float64, rate float64) float64 {
	chance := a.normalChance + a.criticalChance
	value := expectedStacks(rate*a.seconds, chance, 1)
	if out != nil && a.seconds > 0 {
		out[a.name+"ChancePerAttempt"] = chance * 100
		out[a.name+"Duration"] = a.seconds
		out[a.name+"UptimePct"] = value * 100
	}
	return value
}

func (a ailment) damage(out map[string]float64, rate, pct, mitigation float64) float64 {
	if a.seconds <= 0 {
		return 0
	}
	a.uptime(out, rate)
	if a.locked {
		return a.lethalVenom(out, rate, pct, mitigation)
	}
	n := rate * a.seconds
	count := expectedStacks(n, a.normalChance+a.criticalChance, a.limit)
	strongest := expectedStacks(n, a.criticalChance, a.limit)
	if out != nil {
		out[a.name+"Stacks"] = count
	}
	return rules.Number("ailment_dps", a.normal, a.critical, count, strongest, a.magnitude, pct, mitigation)
}

// Первое отравление блокирует следующие до истечения. При равномерных
// ударах пропускаем все попытки внутри окна, затем ждём первого успеха.
// По данным клиента 27353744 некротические яды не занимают обычный лимит.
func (a ailment) lethalVenom(out map[string]float64, rate, pct, mitigation float64) float64 {
	chance := a.normalChance + a.criticalChance
	if rate <= 0 || chance <= 0 {
		return 0
	}
	skipped := max(0, math.Ceil(rate*a.seconds-1e-9)-1)
	perSecond := rate / (skipped + 1/chance)
	ordinary := perSecond * a.seconds
	necrotic := perSecond * a.necroticChance * a.necroticDuration
	critical := a.criticalChance / chance
	dps := func(n float64) float64 {
		return rules.Number("ailment_dps", a.normal, a.critical, n, n*critical, a.magnitude, pct, mitigation)
	}
	if out != nil {
		out["PoisonUptimePct"] = ordinary * 100
		out["PoisonStacks"] = ordinary
		out["NecroticPoisonStacks"] = necrotic
		out["NecroticPoisonDPS"] = dps(necrotic)
	}
	return dps(ordinary + necrotic)
}

// Для равномерной серии попыток считаем вероятность хотя бы одного
// эффекта и, если разрешено, ещё одного. Дробное окно усредняем по фазе.
func expectedStacks(attempts, p float64, limit int) float64 {
	if attempts <= 0 || p <= 0 {
		return 0
	}
	n, f := math.Modf(attempts)
	value := func(n float64) float64 {
		if n == 0 {
			return 0
		}
		if p >= 1 {
			return min(n, float64(limit))
		}
		// E[min(X,L)] = сумма вероятностей X >= k при k от 1 до L.
		miss, result, comb := 0.0, 0.0, 1.0
		for k := 0; k < limit && float64(k) < n; k++ {
			i := float64(k)
			miss += comb * math.Pow(p, i) * math.Pow(1-p, n-i)
			result += max(0, 1-miss)
			comb *= (n - i) / (i + 1)
		}
		return result
	}
	return value(n)*(1-f) + value(n+1)*f
}

// Прибавки к конкретному состоянию и ко всем наносящим урон
// состояниям складываются, независимые множители перемножаются.
func (d SkillDamage) damaging(name, stat string, base float64) float64 {
	v := d.Mods.Resolve(name+stat, nil)
	all := d.Mods.Resolve("Damaging"+stat, nil)
	v.Increased += all.Increased
	v.MoreFactor *= all.MoreFactor
	return max(0, v.Apply(base, modifier.Exact))
}

// Свойство меняет сопротивление лишь для попадания. Урон во времени
// использует исходное сопротивление той же цели.
func (d SkillDamage) frozenResistance(value float64) float64 {
	if d.Mods.Resolve("InvertFrozen", nil).Known {
		value = -value
	}
	if d.Mods.Resolve("IgnoreFrozenResists", nil).Known {
		return min(value, 0)
	}
	return value
}

// CloudPoison возвращает урон в секунду от одного отравления без попадания.
// Время, проведённое целью в облаке, определяет ротация.
func (d SkillDamage) CloudPoison() float64 {
	return d.CloudDose(clientmeta.Ailments().PoisonSeconds).DPS
}

// IgnitePotency возвращает урон в секунду при успешном поджоге до защиты цели.
// Вероятность наложения и оставшееся время обрабатываются в ротации.
func (d SkillDamage) IgnitePotency(prior float64) float64 {
	data := clientmeta.Ailments()
	d.PriorFlammability = &prior
	a := d.effect("Ignite", d.IgniteBase(), data.IgniteSeconds, data.FlammabilityStep)
	chance := a.normalChance + a.criticalChance
	if chance <= 0 {
		return 0
	}
	return rules.Number("ailment_dps", a.normal, a.critical, 1, a.criticalChance/chance, a.magnitude, data.IgnitePct, 1)
}

// IgniteAfterDefence учитывает сопротивление цели и изменение получаемого урона.
func (d SkillDamage) IgniteAfterDefence(base float64) float64 {
	kind := d.IgniteType()
	return base * d.mitigation(kind, false) * (1 + d.Mods.Resolve(kind+"Taken", nil).Base/100)
}

// GroundIgniteDPS применяется к источникам гарантированного поджога без удара.
func (d SkillDamage) GroundIgniteDPS(base float64) float64 {
	magnitude := d.damaging("Ignite", "Magnitude", 1) * d.scale("IgniteFaster", 1)
	return rules.Number("ailment_dps", base, base, 1, 0, magnitude, clientmeta.Ailments().IgnitePct, d.mitigation("Fire", false))
}
