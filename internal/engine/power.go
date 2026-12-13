package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

var metrics = []build.TreePowerMetric{
	{ID: "armourPct", Label: "Броня, %"}, {ID: "evasionPct", Label: "Уклонение, %"}, {ID: "energyShieldPct", Label: "Энергощит, %"},
	{ID: "strength", Label: "Сила"}, {ID: "dexterity", Label: "Ловкость"}, {ID: "intelligence", Label: "Интеллект"},
	{ID: "melee", Label: "Урон в ближнем бою, %"}, {ID: "attack", Label: "Урон атаками, %"}, {ID: "spell", Label: "Урон чарами, %"},
	{ID: "fire", Label: "Урон огнём, %"}, {ID: "cold", Label: "Урон холодом, %"}, {ID: "lightning", Label: "Урон молнией, %"},
	{ID: "castSpeed", Label: "Скорость сотворения чар, %"}, {ID: "attackSpeed", Label: "Скорость атаки, %"},
}

func (c *Calculator) ReadTreePower(ctx context.Context, d *build.Document, q build.TreePowerQuery, progress func(uint32)) (*build.TreePower, error) {
	result := &build.TreePower{Metrics: slices.Clone(metrics)}
	if q.Metric == "" {
		return result, ctx.Err()
	}
	i := slices.IndexFunc(metrics, func(m build.TreePowerMetric) bool { return q.Metric == m.ID })
	if i < 0 {
		return nil, fmt.Errorf("нет такого показателя дерева %q", q.Metric)
	}
	result.Metric = &result.Metrics[i]
	m, err := d.Model()
	if err != nil {
		return nil, err
	}
	m, _ = c.connected(m)
	nodes, choices := activeNodes(m)
	values, err := native.Impacts(m.Class, m.AscendancyID, nodes, choices, q.Metric, int(q.MaxDistance))
	if err != nil {
		return nil, err
	}
	for _, v := range values {
		if !matchesAllocation(v.Taken, q.Allocation) {
			continue
		}
		result.Entries = append(result.Entries, build.TreePowerEntry{ID: uint32(v.ID), Name: v.Name, Kind: v.Kind, Allocated: v.Taken, Distance: uint32(v.Distance), Power: v.Value, PathPower: v.Total, PowerText: fmt.Sprintf("%+g", v.Value), PathPowerText: fmt.Sprintf("%+g", v.Total)})
	}
	if progress != nil {
		progress(100)
	}
	return result, ctx.Err()
}

func (w *Workbench) powerRequest(ctx context.Context, a row) (row, error) {
	switch str(a, "action") {
	case "catalog":
		return row{"entries": metrics}, nil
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
