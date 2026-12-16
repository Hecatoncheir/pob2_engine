package native

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// PoisonHit отделяет шанс от силы одного успешного отравления.
// Длительность и одновременные яды отслеживаются по времени попаданий.
type PoisonHit struct {
	Chance, DPS, Seconds, Limit float64
	Locked                      bool
}

func (d SkillDamage) PoisonHit() PoisonHit {
	if d.Mods.Resolve("WitherHitsOnly", nil).Known {
		return PoisonHit{}
	}
	values := clientmeta.Ailments()
	a := d.effect("Poison", d.Stats["PhysicalAverage"]+d.Stats["ChaosAverage"], values.PoisonSeconds, 0)
	chance := a.normalChance + a.criticalChance
	if chance <= 0 || a.seconds <= 0 {
		return PoisonHit{}
	}
	dps := rules.Number("ailment_dps", a.normal, a.critical, 1, a.criticalChance/chance, a.magnitude, values.PoisonPct, d.mitigation("Chaos", false))
	return PoisonHit{Chance: chance, DPS: dps, Seconds: a.seconds, Limit: float64(a.limit), Locked: a.locked}
}

// CloudDose описывает яд без отдельного попадания. Критический удар
// и меткость стрелы не применяются к базовому урону облака.
func (d SkillDamage) CloudDose(seconds float64) PoisonHit {
	if seconds <= 0 || d.Mods.Resolve("WitherHitsOnly", nil).Known {
		return PoisonHit{}
	}
	a := d.effect("Poison", d.Stats["PhysicalAverage"]+d.Stats["ChaosAverage"], seconds, 0)
	if a.seconds <= 0 {
		return PoisonHit{}
	}
	dps := rules.Number("ailment_dps", a.normal, a.critical, 1, 0, a.magnitude, clientmeta.Ailments().PoisonPct, d.mitigation("Chaos", false))
	return PoisonHit{Chance: 1, DPS: dps, Seconds: seconds, Limit: float64(a.limit), Locked: a.locked}
}
