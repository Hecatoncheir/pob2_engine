package engine

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

var scenarioChoices = []row{
	{"value": "basic", "label": "Базовые условия"},
	{"value": "custom", "label": "Пользовательский"},
	{"value": "first", "label": "Первый удар"},
	{"value": "clear", "label": "Зачистка карты"},
	{"value": "boss", "label": "Длительный бой с боссом"},
	{"value": "peak", "label": "Пиковые условия"},
}

// Сценарий задаёт только недостающие параметры копии. В XML остаётся выбор игрока.
func scenarioModel(m build.Model, r *calculation.Result) build.Model {
	mode := m.Config["battleScenario"].Value
	if basicScenario(m) || mode == "custom" {
		return m
	}
	if !slices.ContainsFunc(scenarioChoices, func(v row) bool { return v["value"] == mode }) {
		missing(r, "battleScenario", "Выберите известный сценарий боя.")
		return m
	}
	m.Config = maps.Clone(m.Config)
	defaults := scenarioSettings(mode)
	for _, key := range slices.Sorted(maps.Keys(defaults)) {
		if m.Config[key].Value == "" {
			m.Config[key] = defaults[key]
		}
	}
	assumption(r, "scenario", scenarioNote(mode)+" Явно заданные условия имеют приоритет.")
	return m
}

func scenarioSettings(mode string) map[string]build.ConfigValue {
	clear := mode == "clear"
	peak := mode == "peak"
	flags := map[string]bool{"moving": clear, "rolledRecently": clear, "surrounded": clear || peak, "sprinting": false}
	if mode == "first" {
		for _, key := range []string{"hitEnemyRecently", "critLastEight", "critRecently", "enduranceSpent", "enemyBlinded", "leeching", "enemyBleeding"} {
			flags[key] = false
		}
	}
	if peak || clear {
		flags["killedRecently"] = true
	}
	var m build.Model
	m.Config = map[string]build.ConfigValue{}
	for k, v := range flags {
		setFlag(&m, k, v)
	}
	if mode == "boss" {
		m.Config["rotationSeconds"] = build.ConfigValue{Type: "number", Value: "30"}
		m.Config["enemyProfile"] = build.ConfigValue{Type: "string", Value: "mapBoss"}
	}
	return m.Config
}

func scenarioNote(mode string) string {
	switch mode {
	case "first":
		return "Первый удар без предшествующих событий. FullDPS по-прежнему описывает ротацию с этими исходными условиями."
	case "clear":
		return "Зачистка в движении, после переката и убийства, в окружении врагов."
	case "peak":
		return "Оценка благоприятных условий после убийства в окружении врагов, без движения. Учитываются доступные положительные события."
	default:
		return "Бой на месте с боссом карты, без окружения и переката. По умолчанию 30 секунд."
	}
}

// Вероятность хотя бы одного попадания в окне. При независимых испытаниях
// P(новое) = P(было) + P(не было) × P(попадания).
type recentEvents struct{ hit, crit float64 }

func (e *recentEvents) strike(g *damageGroup, age float64) {
	if age >= 8 || g.minion || g.link != nil || g.damage.Stats["HitDPS"] <= 0 {
		return
	}
	chance, ok := g.damage.Stats["HitChance"]
	if !ok {
		chance = 100
	}
	p := min(1, max(0, chance/100))
	if age < 4 {
		e.hit += (1 - e.hit) * p
	}
	e.crit += (1 - e.crit) * p * min(1, max(0, g.damage.Stats["CritChance"]/100))
}
func (e recentEvents) report(s map[string]float64) {
	s["RecentHitProbability"] = e.hit
	s["RecentCriticalProbability"] = e.crit
}
func recentScenarioEvents(m build.Model, r calculation.Result) map[string]bool {
	s := r.Stats
	likely := func(p float64) bool { return p >= 0.5 || m.Config["battleScenario"].Value == "peak" && p > 0 }
	hit := likely(s["RecentHitProbability"])
	return map[string]bool{
		"hitEnemyRecently": hit, "critLastEight": likely(s["RecentCriticalProbability"]),
		"enduranceSpent": s["EnduranceChargesSpent"] > 0 && s["RotationSeconds"]-s["EnduranceChargesLastSpent"] < 8,
		"leeching":       s["RotationLifeLeeched"]+s["RotationManaLeeched"] > 0,
		"enemyBlinded":   hit && s["ChilledTarget"] > 0 && r.Modifiers.Resolve("BlindChilled", nil).Known,
		"enemyBleeding":  s["BleedDPS"] > 0 && hit,
	}
}

func eventOverrides(m build.Model, pilot calculation.Result) []string {
	events := recentScenarioEvents(m, pilot)
	var inferred []string
	for _, issue := range pilot.Issues {
		key := strings.TrimPrefix(issue.Path, "config.")
		value, ok := events[key]
		if issue.Code != "missing" || !ok || m.Config[key].Value != "" {
			continue
		}
		setFlag(&m, key, value)
		inferred = append(inferred, key)
	}
	return inferred
}

func (c *Calculator) simulateScenario(ctx context.Context, m build.Model, r calculation.Result) (calculation.Result, error) {
	mode := m.Config["battleScenario"].Value
	if mode != "boss" && mode != "clear" && mode != "peak" {
		return c.evaluateRotation(ctx, m, r)
	}
	pilot := r
	pilot.Stats = maps.Clone(r.Stats)
	pilot.Issues = slices.Clone(r.Issues)
	pilot, err := c.evaluateRotation(ctx, m, pilot)
	if err != nil {
		return pilot, err
	}
	keys := eventOverrides(m, pilot)
	if len(keys) == 0 {
		return pilot, nil
	}
	for _, k := range keys {
		value := "нет"
		if m.Config[k].Value == "true" {
			value = "да"
		}
		assumption(&r, "scenario."+k, "Оценка по пробной ротации — "+conditionName(k)+" — "+value+". Для попаданий порог вероятности 50%, на пике достаточно ненулевой вероятности. Оценка применяется ко всему повторному расчёту.")
	}
	return c.evaluateRotation(ctx, m, r)
}
