package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func profileLevel(m build.Model) int {
	for _, key := range []string{"enemyLevel", "areaLevel"} {
		if text := m.Config[key].Value; text != "" {
			n, ok := parseNumber(text)
			if !ok || n < 1 || n > 100 || float64(int(n)) != n {
				return 0
			}
			return int(n)
		}
	}
	if m.Level < 1 || m.Level > 100 {
		return 0
	}
	// Для автоматического выбора используем верхнюю границу обычной цели планировщика.
	return min(m.Level, 85)
}

// Шаблон задаёт только перечисленные в нём стихии. Значение ноль
// внутри диапазона отличается от отсутствующей строки.
func resistanceValues(bands clientmeta.ResistanceBands, level int) map[string]int {
	values := map[string]int{}
	for element, steps := range bands {
		for _, point := range steps {
			if point[0] > level {
				break
			}
			values[element] = point[1]
		}
	}
	return values
}

func profileTemplate(m build.Model) map[string]int {
	id := m.Config["enemyResistanceSet"].Value
	level := profileLevel(m)
	if id == "" || id == "none" || level == 0 {
		return nil
	}
	curves := clientmeta.Opponents().Resistances[id]
	n := configured(m, "enemyResistanceVariant", 1)
	if n < 1 || n > float64(len(curves)) || n != float64(int(n)) {
		return nil
	}
	return resistanceValues(curves[int(n)-1], level)
}

func lifeSource(m build.Model, s map[string]float64) string {
	if s["EnemyLife"] <= 0 {
		return "unknown"
	}
	if configured(m, "enemyFinalLife", 0) > 0 {
		return "manualFinal"
	}
	return "manualScaled"
}

func thresholdSource(m build.Model, s map[string]float64, key, stat string) string {
	if s["Estimated"+stat] > 0 {
		return "estimate"
	}
	if configured(m, key, 0) > 0 {
		return "manual"
	}
	return "unknown"
}

func opponentSources(m build.Model, s map[string]float64) row {
	values := profileTemplate(m)
	src := row{
		"enemyLife":               lifeSource(m, s),
		"enemyAilmentThreshold":   thresholdSource(m, s, "enemyAilmentThreshold", "AilmentThreshold"),
		"electrocutionThreshold":  thresholdSource(m, s, "electrocutionThreshold", "ElectrocutionThreshold"),
		"freezeThreshold":         thresholdSource(m, s, "freezeThreshold", "FreezeThreshold"),
		"enemyHeavyStunThreshold": thresholdSource(m, s, "enemyHeavyStunThreshold", "HeavyStunThreshold"),
	}
	for _, element := range []string{"Fire", "Cold", "Lightning", "Chaos"} {
		key := "enemy" + element + "Resist"
		src[key] = "default"
		if _, ok := values[element]; ok {
			src[key] = "template"
		}
		if m.Config[key].Value != "" {
			src[key] = "manual"
		}
		if _, ok := s["Enemy"+element+"Resist"]; !ok {
			src[key] = "unused"
		}
	}
	if monster, ok := clientmeta.Opponents().Monsters[m.Config["enemyProfile"].Value]; ok {
		src["profile"] = "client"
		src["profileModifiers"] = monster.Mods
	}
	return src
}
