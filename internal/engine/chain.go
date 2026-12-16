package engine

import (
	"fmt"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

type sequence struct {
	clientmeta.Chain
	level, quality int
}

func sequenceOf(g build.Gem) (sequence, bool) {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || chains[0].Unused || len(chains[0].Linked) == 0 || len(chains[0].Root.Parts) == 0 {
		return sequence{}, false
	}
	return sequence{chains[0], g.Level, g.Quality}, true
}

func (q sequence) value(a clientmeta.Action, key string) float64 {
	if len(a.Parts) == 0 {
		return 0
	}
	return a.Parts[0].Value(q.level, key) + a.QualityBonus(q.quality, key)
}
func (q sequence) root(key string) float64  { return q.value(q.Root, key) }
func (q sequence) child(key string) float64 { return q.value(q.Linked[0], key) }

func (q sequence) describe(r *calculation.Result) {
	s := r.Stats
	s["ChainLevel"] = float64(q.level)
	s["LinkedActions"] = float64(len(q.Linked))
	q.describePart(s, "ChainRoot", q.Root)
	for i, a := range q.Linked {
		q.describePart(s, fmt.Sprintf("ChainAction%d", i+1), a)
	}
}

// Расчёт показывает базовые величины отдельно от исполненных
// событий. Само наличие строки в клиенте не добавляет попаданий.
func (q sequence) describePart(s map[string]float64, prefix string, a clientmeta.Action) {
	q.partValues(s, prefix, a)
	t := a.Timing(q.level)
	s[prefix+"CastSeconds"] = t.Cast
	for k, n := range t.Cost {
		s[prefix+k+"Cost"] = n
	}
	if t.Base > 0 {
		s[prefix+"AttackSeconds"] = t.Base
	}
	if t.Speed != 0 {
		s[prefix+"AttackSpeedPct"] = t.Speed
	}
	if t.Added != 0 {
		s[prefix+"AddedSeconds"] = t.Added
	}
	if cd := a.Cooldown[q.level]; cd[1] > 0 {
		s[prefix+"StoredUses"] = float64(cd[0])
		s[prefix+"Cooldown"] = float64(cd[1]) / 1000
	}
	for _, key := range []string{"base_skill_effect_duration", "base_totem_duration", "base_secondary_skill_effect_duration"} {
		if ms := q.value(a, key); ms > 0 {
			s[prefix+"Duration"] = ms / 1000
			break
		}
	}
}

func (q sequence) partValues(s map[string]float64, prefix string, a clientmeta.Action) {
	for i, p := range a.Parts {
		key := fmt.Sprintf("%sPart%d", prefix, i+1)
		if scale := p.Damage[q.level]; scale > 0 && !p.Has("base_deal_no_damage") {
			s[key+"AttackDamagePct"] = scale / 100
		}
		if crit := p.Critical[q.level]; crit > 0 {
			s[key+"BaseCritChance"] = crit / 100
		}
		q.spellValues(s, key, p)
	}
	q.requirements(s, prefix, a)
}

func (q sequence) requirements(s map[string]float64, prefix string, a clientmeta.Action) {
	for k, label := range map[string]string{
		"base_number_of_projectiles":                         "Projectiles",
		"base_skill_detonation_time":                         "DetonationMS",
		"active_skill_requires_X_glory":                      "RequiredGlory",
		"generic_ongoing_trigger_maximum_energy":             "EnergyLimit",
		"base_number_of_totems_allowed":                      "TotemLimit",
		"active_skill_requires_X_endurance_charges":          "RequiredEnduranceCharges",
		"active_skill_requires_X_power_or_endurance_charges": "RequiredPowerOrEnduranceCharges",
	} {
		if value := q.value(a, k); value > 0 {
			s[prefix+label] = value
		}
	}
}

func describePending(r *calculation.Result, g build.Gem, source string) bool {
	q, ok := sequenceOf(g)
	if !ok {
		return false
	}
	q.describe(r)
	if q.granted() != "" {
		q.prepareGranted(r, source)
		return true
	}
	warn(r, source, q.pending(r))
	return true
}

func (q sequence) pending(r *calculation.Result) string {
	a := q.Linked[0]
	if strings.HasPrefix(a.ID, "Command") {
		r.Stats["MinionCommandManaCost"] = a.Timing(q.level).Cost["Mana"]
		r.Stats["MinionCommandSeconds"] = a.Timing(q.level).Cast
		return "Показаны затраты и время команды. Не рассчитаны атаки приспешника и результат команды."
	}
	switch q.Root.Kind {
	case "summon":
		return "Не рассчитаны самостоятельные действия призванного существа и их связь с умением."
	case "trigger":
		return "Не рассчитан запуск вложенных умений. Необходимы совместимое умение и событие запуска."
	case "warcry":
		return "Не рассчитаны усиленные кличем атаки и их вторичные попадания."
	case "buff":
		return "Не рассчитаны условия срабатывания и действие усиления в ротации."
	case "curse":
		return "Не рассчитан эффект связанного действия на проклятой цели."
	}
	return "Не рассчитаны условия и порядок попаданий связанных действий."
}

func (q sequence) stages(m build.Model) float64 {
	limit := math.Floor(q.root("sandstorm_waltz_max_stages"))
	return min(limit, max(0, math.Floor(configured(m, "sandStages", limit))))
}

func (q sequence) spellValues(s map[string]float64, key string, p clientmeta.Part) {
	for _, element := range damageElements {
		suffix := "_base_" + strings.ToLower(element) + "_damage"
		low := p.Value(q.level, "spell_minimum"+suffix)
		high := p.Value(q.level, "spell_maximum"+suffix)
		if high > 0 {
			s[key+element+"BaseAverage"] = (low + high) / 2
		}
	}
}
