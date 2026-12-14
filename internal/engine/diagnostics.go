package engine

import (
	"fmt"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func diagnostic(r *calculation.Result, code, path, message string) {
	r.Issues = append(r.Issues, build.Issue{Code: code, Path: path, Message: message})
}

func missing(r *calculation.Result, key, message string) {
	diagnostic(r, "missing", "config."+key, message)
}
func assumption(r *calculation.Result, path, message string) {
	diagnostic(r, "estimate", path, message)
}

func pending(issue build.Issue) bool {
	return issue.Code != "info" && issue.Code != "estimate" && issue.Code != "calculated"
}

func describeCalculation(r *calculation.Result) {
	if r.Stats["StormTrials"] > 0 {
		diagnostic(r, "calculated", "rotation", "Рассчитаны применения чар, расход маны и события попаданий в ротации молнии.")
	}
	if r.Stats["OrbDischarges"] > 0 {
		diagnostic(r, "calculated", "orbs", "Разряды и повторы сфер входят в урон группы.")
	}
	if r.Stats["StaticShocksDPS"] > 0 {
		diagnostic(r, "calculated", "rotation.static", "Попадания «Статического шока» включены в урон поддерживаемой группы.")
	}
	if r.Stats["ChoirBoltUses"] > 0 {
		diagnostic(r, "calculated", "rotation.bolt", "Срабатывания «Хора бури» рассчитаны с учётом перезарядки.")
	}
}

func coverage(issues []build.Issue) row {
	counts := map[string]int{}
	seen := map[string]bool{}
	for _, issue := range issues {
		id := issue.Code + "\x00" + issue.Message
		if seen[id] {
			continue
		}
		seen[id] = true
		counts[issue.Code]++
	}
	status := "estimated"
	if len(messages(issues)) > 0 {
		status = "partial"
	}
	return row{"status": status, "counts": counts, "verifiedInGame": false}
}

func conditionName(key string) string {
	for _, f := range encounterFields {
		if f.key == key {
			return strings.TrimSpace(f.name)
		}
	}
	return key
}

func missingPassives(r *calculation.Result, nodes []native.Node) {
	for _, node := range nodes {
		for _, key := range node.Missing {
			missing(r, key, fmt.Sprintf("Узел %d (%s). Задайте условие «%s».", node.Position, node.Name, conditionName(key)))
		}
	}
}

// Отсутствие источника урона отличается от нулевого результата короткого боя.
func describeRotation(m build.Model, r *calculation.Result) {
	if _, ok := r.Stats["FullDPS"]; ok {
		return
	}
	message := "Для расчёта DPS добавьте атакующее умение или чары на вкладке «Умения»."
	if len(m.Groups) > 0 {
		message = "Для расчёта DPS включите хотя бы одну группу умений и её участие в ротации."
	}
	for _, g := range m.Groups {
		if included(g, false) {
			message = "DPS ротации недоступен. Проверьте выбранное умение, экипировку и условия расчёта."
			break
		}
	}
	diagnostic(r, "info", "rotation.unavailable", message)
}
