package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const soleraiSupport = "SupportSoleraisSpitePlayer"

func (f *fight) prepareSun(m build.Model, r *calculation.Result, g *damageGroup, c clientmeta.Chain, source string) {
	a, ok := linkedEventAction(c, false)
	if !ok || a.ID != "SoleraisSpiteOrbPlayer" {
		warn(r, source, "Не найдено действие Солнца Солераи.")
		return
	}
	level := g.triggerLevel(m.Groups[g.index-1].Gems[0].Level)
	v := &gemTrigger{id: soleraiSupport, level: level, part: a.Parts[0]}
	v.hit = triggeredPart(g, a, level, "Fire", 0)
	if !v.hit.prepareCooldown(a, level) || a.Cooldown[level][1] <= 0 || v.value("base_skill_effect_duration") <= 0 {
		warn(r, source, "Не определены длительность и перезарядка Солнца Солераи.")
		return
	}
	if m.Config["enemyIgnited"].Value == "true" && (configured(m, "igniteRemainingSeconds", 0) <= 0 || configured(m, "enemyIgniteDPS", 0) <= 0) {
		missing(r, source, "Для начального поджога задайте оставшееся время и урон в секунду.")
	}
	t := &f.gems
	t.track, t.burns.enabled, t.burns.timed = true, true, true
	g.events = append(g.events, v)
	t.stats["SoleraiDuration"] = g.damage.Mods.Resolve("SkillDuration", nil).Apply(v.value("base_skill_effect_duration")/1000, modifier.Exact)
	t.stats["SoleraiRadius"] = v.value(areaRadius) * areaScale(g.damage.Mods, 0, 0) / 10
	t.stats["SoleraiCooldown"] = v.hit.hit.damage.Stats["Cooldown"]
	assumption(r, source, "Поддержанные чары не поджигают. При поглощении поджог на основной цели прекращается. Распространение на соседей учитывается отдельно при условии, что они остаются в радиусе Солнца.")
}

// Перенос поджога не создаёт второе попадание по исходной цели.
func (f *fight) consumeForSun(g *damageGroup, v *gemTrigger) {
	t := &f.gems
	t.burns.advance(f.now)
	left := t.igniteUntil - f.now
	if left <= timeEpsilon || math.IsInf(left, 1) || t.igniteDPS <= 0 {
		return
	}
	if v.credit.take(g.damage.ExpectedHits()) < 1 || !v.ready(f.now) {
		return
	}
	t.add("SoleraiSuns", 1)
	t.add("SoleraiIgniteConsumed", t.igniteDPS*left)
	t.add("SoleraiNearbyIgnites", float64(t.nearby))
	f.consumeAilment(consumableIgnite)
}
