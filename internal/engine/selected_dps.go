package engine

import (
	"maps"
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

// Отдельная часть умения без дополнительных атак и пауз из-за ресурсов.
// Фактическая ротация по-прежнему включает все эффекты и время разгона.
func (g *damageGroup) selectedDPS(r *calculation.Result) {
	s := r.Stats
	rate := g.pulses.sustainedRate(s["UsesPerSecond"])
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
func (g *damageGroup) prepareBomb(r *calculation.Result) {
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
	exposure := g.damage.Mods.Resolve("ExposureEffect", nil).Apply(stats["active_skill_all_elemental_exposure_magnitude"], modifier.Exact)
	g.pulses = &pulsePlan{delay: delay, duration: delay, interval: delay, limit: int(stats["base_maximum_number_of_frost_bombs"])}
	resist := make(map[string]float64)
	maps.Copy(resist, g.damage.Target.Resist)
	g.damage.Target.Resist = resist
	for _, key := range []string{"Cold", "Fire", "Lightning"} {
		g.damage.Target.Resist[key] -= exposure
	}
	g.damage.Stats["BombExposurePct"] = exposure
	g.damage.Stats["BombDelaySeconds"] = delay
	assumption(r, "target.bomb", "Цель остаётся в области до взрыва. Учтена базовая восприимчивость для взрыва самой бомбы. Усиление повторными импульсами и влияние на другие группы не моделируются.")
}
