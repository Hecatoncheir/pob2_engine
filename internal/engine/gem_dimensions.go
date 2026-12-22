package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

// Радиусы указаны в единицах клиента. У разных частей одного умения они различаются.
func gemDimensions(r *calculation.Result, g build.Gem) {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 {
		return
	}
	parts := chains[0].Root.Parts
	if ammo, ok := clientmeta.Ammo(g.ID); ok {
		parts = ammo.Shot.Parts
	}
	index := max(g.StatSet, 1) - 1
	if index >= len(parts) {
		return
	}
	p := parts[index]
	if distance := p.Value(g.Level, "melee_range_+") + chains[0].Root.QualityBonus(g.Quality, "melee_range_+"); distance != 0 {
		r.Stats["ActionMeleeRangeBonus"] = distance / 10
	}
	gemRadii(r, g, p)
	if ms := p.Value(g.Level, "base_skill_effect_duration"); ms > 0 {
		r.Stats["GemEffectSeconds"] = ms / 1000
	}
	if g.ID == ragingSpiritsID {
		if duration := r.Modifiers.Resolve("MinionDuration", nil); duration.Known {
			r.Modifiers.Add("SkillDuration", modifier.Increase, duration.Increased, g.ID)
		}
	}
}

func gemRadii(r *calculation.Result, g build.Gem, p clientmeta.Part) {
	read := func(key string) float64 {
		// В Frost Bomb прибавка уровня к радиусу хранится отдельно от базы.
		if p.ID == "FrostBombPlayer" && key == "active_skill_base_area_of_effect_radius" {
			return p.Stats[key] + p.Values[g.Level][key]
		}
		return p.Value(g.Level, key)
	}
	for _, field := range []struct{ key, metric string }{
		{"active_skill_base_area_of_effect_radius", "SkillRadius"},
		{"active_skill_base_secondary_area_of_effect_radius", "SecondaryRadius"},
		{"active_skill_base_tertiary_area_of_effect_radius", "TertiaryRadius"},
	} {
		if base := read(field.key); base > 0 {
			r.Stats["Base"+field.metric] = base
		}
	}
	// Фиксированный радиус и масштабируемая область могут быть у одной части.
	if fixed := read("active_skill_unscalable_area_of_effect_radius"); fixed > 0 {
		r.Stats["UnscalableRadius"] = fixed
	}
}

func resolveDimensions(r *calculation.Result) {
	s := r.Stats
	if n := r.Modifiers.Resolve("SpellEchoes", nil).Base; n > 0 {
		s["SpellEchoes"] = n
		s["EchoAreaIncreasePct"] = r.Modifiers.Resolve("EchoArea", nil).Increased
		assumption(r, "support.echo", "Повторы требуют времени, оплачивается первое применение. Площадь эха указана отдельно, цель остаётся в области.")
	}
	if v := r.Modifiers.Resolve("StunBuildup", nil); v.Known {
		s["StunBuildupPct"] = v.Apply(100, modifier.Exact)
	}
	scale := math.Sqrt(max(0, r.Modifiers.Resolve("SkillArea", nil).Apply(1, modifier.Exact)))
	for _, name := range []string{"SkillRadius", "SecondaryRadius", "TertiaryRadius"} {
		base := s["Base"+name]
		if base <= 0 {
			continue
		}
		if name == "SkillRadius" {
			base += s["QualityRadius"]
		}
		if name == "SecondaryRadius" {
			base += s["QualitySecondaryRadius"]
		}
		s[name] = math.Max(0, base) * scale
	}
	if base := s["GemEffectSeconds"]; base > 0 {
		base += (r.Modifiers.Resolve("DurationMs", nil).Base + s["QualityEffectDurationMs"]) / 1000
		s["SkillEffectSeconds"] = max(0, r.Modifiers.Resolve("SkillDuration", nil).Apply(base, modifier.Exact))
	}
}

// Бонус к пределу применяем в той очереди, которая действительно создаёт объекты.
func applyLimitSupport(r *calculation.Result, skill string, g build.Gem, source string) bool {
	if skill != orbID && skill != ragingSpiritsID {
		return false
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) != 1 || len(chains[0].Linked) != 0 {
		return false
	}
	p := chains[0].Root.Parts[0]
	if skill == orbID && p.Has("skill_has_double_limit") && p.Has("randomly_curse_self_on_skill_use") {
		r.Modifiers.Add("DoubleOrbLimit", modifier.Base, 1, source)
		warn(r, source, "Предел сфер удвоен. Случайное проклятие на персонаже при создании сферы не рассчитано.")
		return true
	}
	n := p.Stats["base_limit_+"]
	duration, ok := p.Stats["support_limit_skill_effect_duration_+%_final"]
	if !ok || n <= 0 || len(p.Stats) != 2 || len(p.Flags)+len(p.Values) != 0 {
		return false
	}
	limit := "OrbLimit"
	if skill == ragingSpiritsID {
		limit = "RagingSpiritLimit"
	}
	r.Modifiers.Add(limit, modifier.Base, n, source)
	r.Modifiers.Add("SkillDuration", modifier.More, duration, source)
	return true
}

// Множитель из таблицы уровня и прибавка качества меняют одно свойство.
func spellHitEffects(r *calculation.Result, skill build.Gem, source string) {
	chains := clientmeta.Actions(skill.ID)
	if len(chains) != 1 || skill.StatSet > 1 || !clientmeta.IsSpell(skill.ID) {
		return
	}
	a := chains[0].Root
	if len(a.Parts) == 0 {
		return
	}
	p := a.Parts[0]
	switch a.ID {
	case "EnervatingNovaPlayer":
		const key = "active_skill_electrocutes_as_though_dealt_damage_+%_final"
		if p.Has("base_lightning_damage_can_electrocute") {
			r.Modifiers.Add("CanElectrocute", modifier.Base, 1, source)
		}
		r.Modifiers.Add("ElectrocuteBuildup", modifier.More, p.Value(skill.Level, key)+a.QualityBonus(skill.Quality, key), source)
		assumption(r, source+".ring", "Цель находится в кольце. Урон у внешней границы и электризация от других умений во время ослабления не учтены.")
	case "VileDisruptionPlayer":
		r.Modifiers.Add("SupportImpales", modifier.Base, p.Value(skill.Level, "inflict_impale_X_times_on_hit"), source)
		r.Modifiers.Add("ImpaleMagnitude", modifier.Increase, p.Value(skill.Level, "impale_magnitude_+%"), source)
		assumption(r, source+".impale", "Рассчитано попадание взрыва по соседней цели после добивания. Момент добивания принят равным моменту применения.")
	}
}
