package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

var metrics = []build.TreePowerMetric{
	{ID: "blockChancePct", Label: "Увеличение шанса блока, %"}, {ID: "manaBeforeLife", Label: "Урон из маны до здоровья, %"},
	{ID: "deflectionPct", Label: "Рейтинг отклонения, %"}, {ID: "deflectionFromEvasion", Label: "Уклонение в рейтинг отклонения, %"},
	{ID: "armourPct", Label: "Броня, %"}, {ID: "evasionPct", Label: "Уклонение, %"}, {ID: "energyShieldPct", Label: "Энергощит, %"},
	{ID: "strength", Label: "Сила"}, {ID: "dexterity", Label: "Ловкость"}, {ID: "intelligence", Label: "Интеллект"},
	{ID: "melee", Label: "Урон в ближнем бою, %"}, {ID: "attack", Label: "Урон атаками, %"}, {ID: "spell", Label: "Урон чарами, %"},
	{ID: "fire", Label: "Урон огнём, %"}, {ID: "cold", Label: "Урон холодом, %"}, {ID: "lightning", Label: "Урон молнией, %"},
	{ID: "castSpeed", Label: "Скорость сотворения чар, %"}, {ID: "attackSpeed", Label: "Скорость атаки, %"},
	{ID: "manaRegenRatePct", Label: "Регенерация маны, %"}, {ID: "movementSpeedPct", Label: "Скорость передвижения, %"},
	{ID: "projectileSpeedPct", Label: "Скорость снарядов, %"}, {ID: "minionDamagePct", Label: "Урон приспешников, %"},
	{ID: "minionLifePct", Label: "Здоровье приспешников, %"}, {ID: "accuracyPct", Label: "Меткость, %"},
}

func (c *Calculator) ReadTreePower(ctx context.Context, d *build.Document, q build.TreePowerQuery, progress func(uint32)) (*build.TreePower, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	result := &build.TreePower{Metrics: powerMetrics()}
	if q.Metric == "" {
		return result, ctx.Err()
	}
	i := slices.IndexFunc(result.Metrics, func(m build.TreePowerMetric) bool { return q.Metric == m.ID })
	if i < 0 {
		return nil, fmt.Errorf("нет такого показателя дерева %q", q.Metric)
	}
	result.Metric = &result.Metrics[i]
	m, err := d.Model()
	if err != nil {
		return nil, err
	}
	m, _ = c.connected(m)
	if i >= len(metrics) {
		result.Entries, err = c.powerCalculator(m).statPower(ctx, m, q, progress)
		return result, err
	}
	nodes, choices := activeNodes(m)
	encounter, _ := c.encounter(m, &calculation.Result{})
	values, err := encounter.Conditions.RouteImpacts(m.Class, m.AscendancyID, nodes, choices, q.Metric, int(q.MaxDistance), inactiveNodes(m))
	if err != nil {
		return nil, err
	}
	for _, v := range values {
		if !matchesAllocation(v.Taken, q.Allocation) {
			continue
		}
		result.Entries = append(result.Entries, powerEntry(v.ID, v.Name, v.Kind, v.Taken, v.Distance, v.Value, v.Total))
	}
	slices.SortFunc(result.Entries, comparePower)
	if progress != nil {
		progress(100)
	}
	return result, ctx.Err()
}

func (w *Workbench) powerRequest(ctx context.Context, a row) (row, error) {
	switch str(a, "action") {
	case "catalog":
		return row{"entries": powerMetrics()}, nil
	case "start":
		q := build.TreePowerQuery{Metric: str(a, "stat"), MaxDistance: uint32(num(a, "maxDistance"))}
		power, err := w.ReadTreePower(ctx, w.doc, q, nil)
		if err != nil {
			return nil, err
		}
		w.power = power
		w.job++
		return row{"job": w.job}, nil
	case "cancel":
		if num(a, "job") == w.job {
			w.power = nil
		}
		return row{"cancelled": true}, nil
	}
	if w.power == nil || num(a, "job") != w.job {
		return nil, fmt.Errorf("повторите поиск узлов")
	}
	return w.powerRows(str(a, "allocation")), nil
}

func matchesAllocation(taken bool, filter string) bool {
	return !(taken && filter == "unallocated" || !taken && filter == "allocated")
}

func (w *Workbench) powerRows(allocation string) row {
	rows := []row{}
	for _, v := range w.power.Entries {
		if !matchesAllocation(v.Allocated, allocation) {
			continue
		}
		rows = append(rows, row{"id": v.ID, "name": v.Name, "allocated": v.Allocated, "type": v.Kind, "pathDist": v.Distance, "power": v.Power, "pathPower": v.PathPower, "powerStr": v.PowerText, "pathPowerStr": v.PathPowerText})
	}
	return row{"entries": rows, "complete": true, "job": w.job, "source": source}
}
