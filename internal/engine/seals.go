package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Печати — ресурс одной группы. Неполная печать переживает применение,
// а время сверх максимума не даёт запаса на следующую серию.
type sealBank struct {
	last, credit                                                float64
	limit, interval, blocks, area, projectiles, repeats, echoes float64
	broken, extra, peak                                         float64
}

func sealSupport(m build.Model, r *calculation.Result, gem build.Gem, source string) bool {
	p, ok := supportPart(gem.ID)
	if !ok || !p.Has("base_skill_is_sealed_skill") {
		return false
	}
	if r.Modifiers.Resolve("Seals", nil).Known {
		warn(r, source, "К умению уже применён источник печатей.")
		return true
	}
	v := func(k string) float64 { return p.Value(gem.Level, k) }
	add := func(k string, n float64) {
		if n != 0 {
			r.Modifiers.Add(k, modifier.Base, n, source)
		}
	}
	add("Seals", v("base_maximum_seals_for_skill"))
	add("SealInterval", v("support_%_of_total_cast_time_as_base_skill_seal_gain_interval"))
	add("SealSeconds", v("base_skill_seal_gain_interval_ms")/1000)
	add("SealArea", v("skill_area_of_effect_+%_per_broken_seal"))
	add("SealProjectiles", v("skill_additional_projectiles_per_seal_broken"))
	add("SealRepeats", v("skill_rapid_fire_repeats_per_broken_seal"))
	add("RepeatDamage", v("support_spell_rapid_fire_repeat_use_damage_+%_final"))
	add("SealEchoes", v("skill_echoes_per_seal_broken"))
	if n := v("skill_gain_seal_every_x_hits_blocked"); n > 0 {
		add("SealBlocks", n)
		add("SealBlockRate", configured(m, "blockRate", 0))
		if m.Config["blockRate"].Value == "" {
			missing(r, source, "Для получения печатей при блокировании задайте число блоков в секунду.")
		}
	}
	if ms := clientmeta.Actions(gem.ID)[0].Root.Cooldown[gem.Level][1]; ms > 0 {
		r.Stats["BaseCooldown"] += float64(ms) / 1000
		add("BaseCooldown", float64(ms)/1000)
	}
	if p.Has("random_projectile_direction") {
		assumption(r, source, "Дополнительные снаряды летят в случайных направлениях. Их количество показано отдельно от попаданий по основной цели.")
	}
	assumption(r, source, "Перед началом боя временные печати заполнены. Печати от блоков накапливаются только в бою. Быстрые повторы не требуют повторной оплаты.")
	return true
}

func (g *damageGroup) prepareSeals() {
	limit := g.bonus("Seals")
	if limit <= 0 {
		return
	}
	b := &sealBank{limit: limit, credit: limit, blocks: g.bonus("SealBlocks"), area: g.bonus("SealArea"), projectiles: g.bonus("SealProjectiles"), repeats: g.bonus("SealRepeats"), echoes: g.bonus("SealEchoes")}
	b.interval = g.bonus("SealSeconds") + g.bonus("SealInterval")/100/g.damage.Stats["Speed"]
	b.interval /= max(.01, 1+g.bonus("SealFrequency")/100)
	if b.blocks > 0 {
		b.credit = 0
	}
	g.seals = b
}

func (g *damageGroup) openSeals(now float64, plan *strikePlan) int {
	b := g.seals
	if b == nil {
		return 0
	}
	elapsed := now - b.last
	b.last = now
	if b.blocks > 0 {
		b.credit += elapsed * g.bonus("SealBlockRate") / b.blocks
	} else if b.interval > 0 {
		b.credit += elapsed / b.interval
	}
	b.credit = min(b.limit, b.credit)
	n := math.Floor(b.credit + timeEpsilon)
	b.credit = max(0, b.credit-n)
	b.broken += n
	b.peak = max(b.peak, b.area*n)
	b.extra += n * b.projectiles
	plan.repeats += int(n * b.echoes)
	return int(n * b.repeats)
}

func (g *damageGroup) reportSeals(s map[string]float64, prefix string) {
	if b := g.seals; b != nil {
		s[prefix+"BrokenSeals"] = b.broken
		s[prefix+"SealInterval"] = b.interval
		s[prefix+"SealAreaPeakPct"] = b.peak
		s[prefix+"SealProjectiles"] = b.extra
		s["UnleashRepeats"] += b.broken * b.repeats
	}
}
