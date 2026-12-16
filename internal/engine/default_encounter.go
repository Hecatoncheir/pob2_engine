package engine

import (
	"fmt"
	"math"
	"strconv"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func basicScenario(m build.Model) bool {
	mode := m.Config["battleScenario"].Value
	return mode == "" || mode == "basic"
}

// Условия подставляются только в рабочую копию модели. В сохранённом
// документе пустое поле продолжает отличаться от явно заданного нуля.
func defaultNumber(m *build.Model, r *calculation.Result, key, stat string, value float64) bool {
	if m.Config[key].Value != "" {
		return false
	}
	m.Config[key] = build.ConfigValue{Type: "number", Value: strconv.FormatFloat(value, 'f', -1, 64)}
	r.Stats[stat] = value
	return true
}

type basicField struct {
	key, stat string
	value     float64
}

func basicFields() []basicField {
	return []basicField{
		{"enemyDistance", "DefaultEnemyDistance", 2},
		{"currentRage", "DefaultCurrentRage", 0},
		{"critWaitSeconds", "DefaultCritWaitSeconds", 0},
		{"supportChannelSeconds", "DefaultSupportChannelSeconds", 0},
		{"reloadRollSeconds", "DefaultReloadRollSeconds", clientmeta.Poise().RollMS / 1000},
	}
}

func encounterDefaults(m build.Model, stats map[string]float64) row {
	values := row{}
	if m.Config["battleScenario"].Value == "" {
		values["battleScenario"] = "basic"
	}
	for _, field := range basicFields() {
		if value, ok := stats[field.stat]; ok {
			values[field.key] = value
		}
	}
	for key, stat := range map[string]string{
		"enemyAilmentThreshold":   "EstimatedAilmentThreshold",
		"freezeThreshold":         "EstimatedFreezeThreshold",
		"electrocutionThreshold":  "EstimatedElectrocutionThreshold",
		"enemyHeavyStunThreshold": "EstimatedHeavyStunThreshold",
	} {
		if value, ok := stats[stat]; ok {
			values[key] = value
		}
	}
	return values
}

func basicConditions(m *build.Model, r *calculation.Result) {
	if m.Config["battleScenario"].Value == "custom" {
		return
	}
	for _, entry := range basicFields() {
		defaultNumber(m, r, entry.key, entry.stat, entry.value)
	}
}

func poiseRank(m build.Model, kind string) string {
	switch kind {
	case "mapBoss", "pinnacle":
		return "unique"
	case "default":
		if m.Config["enemyUnique"].Value == "true" {
			return "unique"
		}
		if m.Config["enemyRare"].Value == "true" {
			return "rare"
		}
	}
	return kind
}

// DefaultMonsterStats хранит разные шкалы для здоровья (20),
// порога состояний (48) и сопротивления накоплению (52).
func estimateAilments(m *build.Model, r *calculation.Result, level int, kind string) {
	if !estimateEnabled(*m) || kind == "" {
		return
	}
	data := clientmeta.Opponents()
	ailment := data.ReferenceCurves["48"][level-1]
	if kind == "mapBoss" || kind == "pinnacle" {
		ailment *= 1 + data.BossThresholdPct[level]/100
	}
	if defaultNumber(m, r, "enemyAilmentThreshold", "EstimatedAilmentThreshold", math.Round(ailment)) {
		assumption(r, "target.ailments", fmt.Sprintf("Порог состояний ≈ %.0f по уровню %d из DefaultMonsterStats. Особые свойства встречи могут менять порог.", ailment, level))
	}
	estimatePoise(m, r, level, kind, data.ReferenceCurves["52"][level-1])
}

func estimatePoise(m *build.Model, r *calculation.Result, level int, kind string, base float64) {
	data := clientmeta.Poise()
	pct := data.Monsters[m.Config["enemyProfile"].Value]
	source := "коэффициент выбранного противника"
	if pct == 0 {
		pct = data.Medians[kind]
		source = "медиана для категории босса"
	}
	if pct == 0 {
		pct = 100
		source = "типовая цель"
	}
	rarity := data.Rarity[poiseRank(*m, kind)]
	poise := math.Floor(base * (100 + rarity) * pct / 10000)
	used := false
	for _, field := range []struct{ key, stat, scale string }{
		{"freezeThreshold", "FreezeThreshold", "Freeze"},
		{"electrocutionThreshold", "ElectrocutionThreshold", "Electrocute"},
		{"enemyHeavyStunThreshold", "HeavyStunThreshold", "HeavyStun"},
	} {
		if field.scale == "Freeze" && m.Config["freezeRate"].Value != "" {
			continue
		}
		value := max(1, math.Ceil(poise/data.Scale[field.scale]))
		if defaultNumber(m, r, field.key, "Estimated"+field.stat, value) {
			used = true
		}
	}
	if !used {
		return
	}
	r.Stats["EstimatedPoiseThreshold"] = poise
	r.Stats["MonsterPoisePct"] = pct
	r.Stats["RarityPoisePct"] = rarity
	assumption(r, "target.poise", fmt.Sprintf("Накопление заморозки, электризации и тяжёлого оглушения оценено для одной цели уровня %d. Поправка за редкость +%g%%, %s %g%%. Для каждого эффекта применяется свой коэффициент GGG.", level, rarity, source, pct))
}
