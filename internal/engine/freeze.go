package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Порог относится к одной цели. Точный порог нужно ввести отдельно,
// он не равен автоматически порогу поджога или шока.
type frostMeter struct {
	chance                                  remainder
	direct, spread                          float64
	chill                                   buffWindow
	mark                                    freezingMark
	threshold, amount, until, uptime, count float64
}

func newFrost(m build.Model) frostMeter {
	if m.Config["freezeRate"].Value != "" {
		return frostMeter{}
	}
	return frostMeter{threshold: configured(m, "freezeThreshold", 0)}
}

func (f *frostMeter) hit(d native.SkillDamage, now, end float64) bool {
	if f.threshold <= 0 || now+1e-9 < f.until || d.Stats["CannotFreeze"] > 0 || d.Stats["ElementalFocus"] > 0 {
		return false
	}
	mult, ok := d.Stats["FreezeMultiplier"]
	if !ok {
		mult = d.Mods.Resolve("FreezeBuildup", nil).Apply(1, modifier.Exact)
	}
	gain := d.ColdBuildup() * mult * f.mark.multiplier(now)
	if pct := d.Stats["FreezeReadyPct"]; pct > 0 && gain > 0 && f.amount >= f.threshold*pct/100 {
		f.amount = f.threshold
	}
	f.amount += gain
	if f.chance.take(d.Stats["DirectFreezeChancePct"]*d.ExpectedHits()/100) > 0 {
		f.direct++
	} else if f.amount+1e-9 < f.threshold {
		return false
	}
	f.mark.consume(now)
	if n := d.Stats["FrostSpreadTargets"]; n > 0 {
		f.spread += n
		f.chill.start(now, end, d.Mods.Resolve("ChillDuration", nil).Apply(8000, modifier.Exact), n)
	}
	f.count++
	f.amount = 0
	f.until = now + d.Mods.Resolve("FreezeDuration", nil).Apply(clientmeta.Ailments().FreezeSeconds, modifier.Exact)
	f.uptime += min(end, f.until) - now
	return true
}

func (f frostMeter) report(stats map[string]float64, seconds float64) {
	f.mark.report(stats, seconds)
	if f.threshold <= 0 {
		return
	}
	if f.direct > 0 {
		stats["ChanceFreezeCount"] = f.direct
	}
	if f.spread > 0 {
		stats["NearbyChillApplications"] = f.spread
		stats["NearbyChillActiveSeconds"] = f.chill.uptime
	}
	stats["FreezeCount"] = f.count
	stats["FreezeUptimePct"] = 100 * f.uptime / seconds
	stats["FreezeBuildupPct"] = 100 * f.amount / f.threshold
}

// У всех групп одна цель. Поправку накладываем один раз после выбора
// ручного или оценочного порога, даже если в ротации есть и удары, и ловушки.
func (f *frostMeter) applyPresence(s map[string]float64) {
	if f.threshold <= 0 {
		return
	}
	f.threshold *= max(0, 1+s["PresenceFreezeThresholdPct"]/100)
	s["EffectiveFreezeThreshold"] = f.threshold
}

func directFreeze(a supportAction, chance float64) {
	a.r.Stats["DirectFreezeChancePct"] = min(100, chance)
	assumption(a.r, a.source+".chance", "Ожидаемые срабатывания заморозки накапливаются вне времени заморозки. Срабатывание замораживает цель без заполнения порога. Заданная частота заморозки имеет приоритет.")
}

func spreadChill(a supportAction, radius float64) {
	s := a.r.Stats
	s["FrostSpreadRadiusMetres"] = radius / 10
	if a.input("frostSpreadDistance") <= radius/10 {
		s["FrostSpreadTargets"] = a.input("nearbyEnemies")
	}
	assumption(a.r, a.source+".spread", "При заморозке охлаждаются указанные соседние противники в радиусе действия. Охлаждение не даёт дополнительного попадания по основной цели.")
}
