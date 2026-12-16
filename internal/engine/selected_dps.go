package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// Частота при длительном применении без стартовой задержки. У снаряда
// ограничено время контакта, у области — число одновременно активных копий.
func (p *pulsePlan) sustainedRate(uses float64) float64 {
	if p == nil {
		return uses
	}
	if p.interval <= 0 || p.duration <= 0 {
		return 0
	}
	rate := math.Ceil(p.duration/p.interval-1e-9) * uses
	if p.limit > 0 {
		rate = min(rate, float64(p.limit)/p.interval)
	}
	return rate
}

// Автоматическая атака имеет урон за одно срабатывание даже без
// события запуска. Частоту срабатываний определяет только ротация.
func (g *damageGroup) triggerAttempt() {
	d := g.damage
	_, herald := d.Stats["HeraldHits"]
	if !herald && g.id != arcticID && g.id != dartID {
		return
	}
	if _, ok := d.Stats["AverageDamage"]; !ok {
		return
	}
	d.Target.HitsPerUse = 1
	d.Stats["DamagePerAttempt"] = d.DamageOnHit() * d.ExpectedHits()
}

// Отдельная часть умения без дополнительных атак и пауз из-за ресурсов.
// Фактическая ротация по-прежнему включает все эффекты и время разгона.
func (g *damageGroup) selectedDPS(r *calculation.Result) {
	s := r.Stats
	rate := g.pulses.sustainedRate(s["UsesPerSecond"])
	// Ожидание на одну попытку с учётом промаха и защиты цели.
	// Динамические состояния ротации в эти два показателя не входят.
	if _, ok := s["HitDPS"]; ok {
		s["DamagePerAttempt"] = g.damage.DamageOnHit() * g.damage.ExpectedHits()
		s["DirectHitDPS"] = s["DamagePerAttempt"] * rate
		if event, ok := rules.Periodic(g.id); ok && event.Contact && g.pulses != nil && g.pulses.interval > 0 {
			s["SingleStreamDPS"] = s["DamagePerAttempt"] / g.pulses.interval
		}
	}
	contribution := g.damage.Calculate(rate, nil)
	hit, dot := contribution.Multipliers(g.damage.Target.Withered)
	s["PartHitDPS"] = contribution.Hits*hit + contribution.BreakBonus
	s["PartAilmentDPS"] = (contribution.Ignite + contribution.Poison + contribution.Bleed) * dot
	// Например, у «Похищения сущности» снаряд и постепенный урон — разные части.
	if _, hasHit := s["HitDPS"]; !hasHit {
		s["PartDotDPS"] = contribution.Dot * dot
	} else {
		s["PartDotDPS"] = 0
	}
	s["SkillPartDPS"] = rules.Number("part_dps", s["PartHitDPS"], s["PartDotDPS"], s["PartAilmentDPS"])
}

// Морозная бомба взрывается однократно по окончании задержки.
// Принимаем, что неподвижная цель получила восприимчивость от импульсов.
func (g *damageGroup) prepareBomb(r *calculation.Result, pulses float64) {
	if g.id != "Metadata/Items/Gems/SkillGemFrostBomb" || g.variant > 1 {
		return
	}
	chains := clientmeta.Actions(g.id)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return
	}
	stats := chains[0].Root.Parts[0].Stats
	delay := stats["base_skill_detonation_time"] / 1000
	if delay <= 0 {
		return
	}
	base := stats["active_skill_all_elemental_exposure_magnitude"]
	limit := stats["active_skill_all_elemental_exposure_compounding_magnitude_cap"] + g.damage.Stats["BombExtraCap"]
	g.damage.Stats["BombExposureCapPct"] = limit
	step := stats["active_skill_all_elemental_exposure_compounding_magnitude"]
	effect := g.damage.Mods.Resolve("ExposureEffect", nil)
	exposure := effect.Apply(min(limit, base+max(0, pulses-1)*step), modifier.Exact)
	g.damage.Stats["BombFirstExposurePct"] = effect.Apply(base, modifier.Exact)
	g.damage.Stats["BombPulses"] = pulses
	g.damage.Stats["BombExposureStepPct"] = effect.Apply(step, modifier.Exact)
	g.pulses = &pulsePlan{delay: delay, duration: delay, interval: delay, limit: int(stats["base_maximum_number_of_frost_bombs"])}
	g.damage = withExposure(g.damage, exposure)
	duration := stats["base_secondary_skill_effect_duration"] / 1000
	g.damage.Stats["BombExposureSeconds"] = g.damage.Mods.Resolve("SkillDuration", nil).Apply(duration, modifier.Exact)
	g.damage.Stats["BombExposurePct"] = exposure
	g.damage.Stats["BombDelaySeconds"] = delay
	assumption(r, "target.bomb", "Цель остаётся в области до взрыва. Базовая восприимчивость действует с момента установки на прямые попадания. Указанное число импульсов распределено равномерно до взрыва, по умолчанию учитывается один. Усиление состояний не моделируется.")
}
