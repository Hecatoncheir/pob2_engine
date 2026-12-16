package engine

import (
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func withExposure(d native.SkillDamage, pct float64) native.SkillDamage {
	resist := make(map[string]float64)
	maps.Copy(resist, d.Target.Resist)
	for _, key := range []string{"Cold", "Fire", "Lightning"} {
		resist[key] -= max(0, pct-d.Target.ExposurePct)
	}
	d.Target.ExposurePct = max(pct, d.Target.ExposurePct)
	d.Target.Resist = resist
	return d
}

// В длительном расчёте для выбранного действия предполагаем, что
// неподвижная цель уже попала под действие бомбы из ротации.
func (p *rotationPlan) bombEstimate(main int, r *calculation.Result) {
	var bomb float64
	var selected *damageGroup
	for _, g := range p.manual {
		bomb = max(bomb, g.damage.Stats["BombExposurePct"])
		if g.index == main {
			selected = g
		}
	}
	if bomb <= 0 || selected == nil || selected.damage.Stats["BombExposurePct"] > 0 || r.Stats["HitDPS"] == 0 {
		return
	}
	skill := *selected
	skill.damage = withExposure(skill.damage, bomb)
	skill.selectedDPS(r)
	r.Stats["PartExposurePct"] = bomb
	assumption(r, "target.exposure", "В длительном расчёте выбранного умения цель уже под действием Морозной бомбы. В ротации учитывается момент установки.")
}

type bombWindow struct{ until, pct, startTime, first, interval, pulses, step float64 }

func (w *bombWindow) start(g *damageGroup, now float64) {
	s := g.damage.Stats
	if s["BombExposurePct"] <= 0 || s["BombExposureSeconds"] <= 0 {
		return
	}
	w.pct = s["BombExposurePct"]
	w.startTime, w.first, w.pulses = now, s["BombFirstExposurePct"], s["BombPulses"]
	w.interval = s["BombDelaySeconds"] / max(1, w.pulses)
	w.step = s["BombExposureStepPct"]
	w.until = now + s["BombExposureSeconds"]
}

// В ротации эффект начинается только после успешного применения.
// У самой бомбы восприимчивость уже учтена при подготовке взрыва.
func (w bombWindow) apply(g *damageGroup, now float64) {
	if w.pct <= 0 || now >= w.until || g.damage.Stats["BombExposurePct"] > 0 {
		return
	}
	before := g.damage
	pct := w.pct
	if w.interval > 0 && w.pulses > 1 {
		steps := min(w.pulses-1, float64(int((now-w.startTime)/w.interval)))
		pct = min(pct, w.first+steps*w.step)
	}
	g.applyExposure(withExposure(before, pct))
}

func (g *damageGroup) applyExposure(after native.SkillDamage) {
	g.exposureHitBonus += after.DirectHits() - g.damage.DirectHits()
	g.exposureParts.AddScaled(after.DirectParts(), 1)
	g.exposureParts.AddScaled(g.damage.DirectParts(), -1)
	g.damage = after
}
