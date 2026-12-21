package native

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Строка описания иногда задаёт несколько параметров, например три
// разных вероятности для первой, второй и третьей ловушки.
type ClientEffect struct {
	Line      string         `json:"line"`
	Stats     map[string]int `json:"stats"`
	BonusOnly bool           `json:"bonusOnly,omitempty"`
	Scenario  bool           `json:"scenario,omitempty"`
	Pending   bool           `json:"pending,omitempty"`
}

//go:embed passive_stats.json
var passiveStatsJSON []byte

type clientIndex map[string]map[string]map[string]int

func decodeClientStats(data []byte) (clientIndex, error) {
	var rows []struct {
		Node string `json:"node"`
		ClientEffect
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	out := clientIndex{}
	for _, row := range rows {
		if row.Node == "" || row.Line == "" || len(row.Stats) == 0 || out[row.Node][row.Line] != nil {
			return nil, fmt.Errorf("пустая или повторная запись PassiveSkills %q, %q", row.Node, row.Line)
		}
		if out[row.Node] == nil {
			out[row.Node] = map[string]map[string]int{}
		}
		out[row.Node][row.Line] = row.Stats
	}
	return out, nil
}

var clientStats, clientStatsErr = decodeClientStats(passiveStatsJSON)

// Неизвестный текст новой лиги нельзя интерпретировать по старому ID.
// Исключаем только совпавшие строки из последующего текстового разбора.
func (n *Node) clientEffects(flags Conditions) modifier.List {
	entries := clientStats[n.ID]
	if n.Unknown == 0 || len(entries) == 0 {
		return nil
	}
	source := fmt.Sprintf("tree.%d", n.Position)
	var mods modifier.List
	var rest []string
	for _, line := range n.Lines {
		stats, found := entries[line]
		if !found || n.Unknown == 0 {
			rest = append(rest, line)
			continue
		}
		entry := ClientEffect{Line: line, Stats: maps.Clone(stats)}
		entry.Pending = !n.clientLine(&entry, source, flags, &mods)
		n.ClientEffects = append(n.ClientEffects, entry)
		n.Unknown--
	}
	n.Lines = rest
	return mods
}

func (n *Node) clientLine(entry *ClientEffect, source string, flags Conditions, mods *modifier.List) bool {
	line, stats := entry.Line, entry.Stats
	if len(stats) == 1 {
		for id, amount := range stats {
			entry.BonusOnly = clientRules[id].bonus
			entry.Scenario = clientRules[id].scenario
			return n.clientStat(id, amount, line, source, flags, mods)
		}
	}
	// В экспорте Delayed Danger одна строка. В PassiveSkills ей
	// соответствуют два независимых параметра с разными условиями.
	if n.ID == "hazards16" && len(stats) == 2 {
		for _, id := range []string{"hazard_duration_+%", "hazard_damage_+%_per_second_while_armed_up_to_100%"} {
			amount, ok := stats[id]
			if !ok || !n.clientStat(id, amount, line, source, flags, mods) {
				return false
			}
		}
		return true
	}
	if n.compoundEffect(stats, source, flags, mods) {
		for _, key := range []string{"immune_to_chill_if_majority_blue_supports_socketed", "offering_skill_target_cullable_enemies_instead", "ascendancy_bear_companion_life_regeneration_rate_per_minute_%", "maximum_chayulas_teachings"} {
			if _, ok := stats[key]; ok {
				entry.Scenario = true
			}
		}
		return true
	}
	return actionEffect(mods, line, source)
}

func (n *Node) clientStat(id string, amount int, line, source string, flags Conditions, mods *modifier.List) bool {
	switch id {
	case "warcries_have_minimum_10_power":
		if line != "Warcries have a minimum of 10 Power" || amount != 20 {
			return false
		}
		amount = 10
	case "connected_notables_grant_armour_display": // connectedArmour
		return true
	case "dummy_master_at_arms_warband_required": // заблокирован до выбора отряда
		return true
	}
	rule, ok := clientRules[id]
	if !ok {
		return actionEffect(mods, line, source)
	}
	if n.clientActive(flags, rule.when) {
		for _, stat := range strings.Fields(rule.stats) {
			mods.Add(stat, rule.kind, float64(amount)*rule.factor, source)
		}
	}
	return true
}

// Для этих механик уже есть общие обработчики самих действий.
func actionEffect(mods *modifier.List, line, source string) bool {
	stat, kind, value := bladeLine(line)
	if stat == "" {
		stat, kind, value = hazardLine(line)
	}
	if stat == "" {
		return false
	}
	mods.Add(stat, kind, value, source)
	return true
}

type clientRule struct {
	stats, kind, when string
	factor            float64
	bonus, scenario   bool
}

func effect(stats, kind, when string, factor float64) clientRule {
	return clientRule{stats: stats, kind: kind, when: when, factor: factor}
}

// Изолированное событие имеет собственные входы и результат. Вклад
// такого события нельзя автоматически прибавлять к урону основной цели.
func scenarioEffect(stats, kind, when string, factor float64) clientRule {
	rule := effect(stats, kind, when, factor)
	rule.scenario = true
	return rule
}

func (n Node) scenarioCount() int {
	count := 0
	for _, e := range n.ClientEffects {
		if e.Scenario {
			count++
		}
	}
	return count
}

// Саму величину можно вычислить, но её влияние на действия пока не моделируется.
func bonusOnly(stats, kind, when string, factor float64) clientRule {
	rule := effect(stats, kind, when, factor)
	rule.bonus = true
	return rule
}

func (n *Node) clientActive(flags Conditions, when string) bool {
	for _, key := range strings.Fields(when) {
		name := strings.TrimPrefix(key, "!")
		if _, known := flags[name]; !known {
			n.Missing = append(n.Missing, name)
			return false
		}
		if !flags.active(key) {
			return false
		}
	}
	return true
}

func (n Node) pendingCount() int {
	count := 0
	for _, effect := range n.ClientEffects {
		if effect.Pending {
			count++
		}
	}
	return count
}

// При автономном расчёте нет слоя диагностики мастерской.
func (r *Result) reportClientIssues() {
	if r.needsRage {
		r.Issues = append(r.Issues, "Не указана текущая ярость")
	}
	for _, n := range r.Nodes {
		for _, key := range n.Missing {
			r.Issues = append(r.Issues, fmt.Sprintf("Позиция %d — не задано условие %s", n.Position, key))
		}
		for _, effect := range n.ClientEffects {
			if effect.Scenario {
				r.Issues = append(r.Issues, fmt.Sprintf("Позиция %d — отдельная оценка события при заданных условиях — %s", n.Position, effect.Line))
			}
			if effect.BonusOnly {
				r.Issues = append(r.Issues, fmt.Sprintf("Позиция %d — определена только величина свойства — %s", n.Position, effect.Line))
			}
			if effect.Pending {
				r.Issues = append(r.Issues, fmt.Sprintf("Позиция %d — свойство распознано, но пока не участвует в расчёте — %s", n.Position, effect.Line))
			}
		}
	}
}

func (n Node) bonusCount() int {
	count := 0
	for _, effect := range n.ClientEffects {
		if effect.BonusOnly {
			count++
		}
	}
	return count
}

// Уровни камней и допустимость экипировки нужны до общей сборки
// модификаторов. В предварительный проход входят только безусловные правила.
func EarlyPassives(class string, asc int, ids []int) modifier.List {
	t, err := characterTree(class, asc)
	if err != nil {
		return nil
	}
	c, err := t.character(class, asc)
	if err != nil {
		return nil
	}
	var result modifier.List
	for _, pos := range ids {
		v, ok := t.Nodes[pos]
		if !ok || !c.available(v) {
			continue
		}
		p := t.skill(c, pos)
		rows := clientStats[p.ID]
		if len(rows) == 0 {
			continue
		}
		for _, line := range p.Lines {
			stats := rows[line]
			if len(stats) != 1 {
				continue
			}
			for key, n := range stats {
				rule, ok := clientRules[key]
				if ok && rule.when == "" {
					result.Add(rule.stats, rule.kind, float64(n)*rule.factor, fmt.Sprintf("tree.%d", pos))
				}
			}
		}
	}
	return result
}
