package engine

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func powerMetrics() []build.TreePowerMetric {
	list := slices.Clone(metrics)
	for _, s := range hoverStats {
		if !strings.HasPrefix(s.key, "tree.") {
			list = append(list, build.TreePowerMetric{ID: s.key, Label: s.label})
		}
	}
	return list
}

// Подготовленные предметы живут только в рамках одного запроса. Для каждой
// копии меняются пассивы, экипировка и распознанные строки остаются прежними.
func (c *Calculator) powerCalculator(m build.Model) *Calculator {
	copy := *c
	copy.preparedItems = make(map[string]equipment)
	for _, id := range c.equipped(m) {
		if item, err := findItem(m, id); err == nil {
			copy.preparedItems[item.Raw] = c.parseItem(item.Raw)
		}
	}
	return &copy
}

func inactiveNodes(m build.Model) map[int]bool {
	blocked := map[int]bool{}
	for key, mode := range m.PassiveAllocations {
		if mode == build.AllocationWeaponSet1 && m.WeaponSet == 2 || mode == build.AllocationWeaponSet2 && m.WeaponSet == 1 {
			id, _ := strconv.Atoi(key)
			blocked[id] = true
		}
	}
	return blocked
}

func (c *Calculator) statPower(ctx context.Context, m build.Model, q build.TreePowerQuery, progress func(uint32)) ([]build.TreePowerEntry, error) {
	before, err := c.evaluate(ctx, m, calculation.Result{Stats: map[string]float64{}})
	if err != nil {
		return nil, err
	}
	base, ok := before.Stats[q.Metric]
	if !ok {
		return nil, fmt.Errorf("показатель %s не рассчитан для текущей сборки", q.Metric)
	}
	nodes, _ := activeNodes(m)
	routes, err := native.PowerRoutes(m.Class, m.AscendancyID, nodes, inactiveNodes(m), int(q.MaxDistance))
	if err != nil {
		return nil, err
	}
	var out []build.TreePowerEntry
	last := 0
	for i, r := range routes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if matchesAllocation(len(r.Nodes) == 0, q.Allocation) {
			entry, ok := c.powerEntry(ctx, m, q.Metric, base, r)
			if ok {
				out = append(out, entry)
			}
		}
		if percent := (i + 1) * 100 / len(routes); progress != nil && percent != last {
			last = percent
			progress(uint32(percent))
		}
	}
	slices.SortFunc(out, comparePower)
	return out, ctx.Err()
}

func comparePower(a, b build.TreePowerEntry) int {
	return cmp.Or(cmp.Compare(b.PathPower, a.PathPower), cmp.Compare(b.Power, a.Power), cmp.Compare(a.Distance, b.Distance), cmp.Compare(a.ID, b.ID))
}

func (c *Calculator) powerEntry(ctx context.Context, m build.Model, key string, base float64, r native.PowerRoute) (build.TreePowerEntry, bool) {
	taken := len(r.Nodes) == 0
	if taken {
		// Изолированный вклад узла без возврата всех зависящих от него очков.
		m.Nodes = slices.DeleteFunc(slices.Clone(m.Nodes), func(id int) bool { return id == r.ID })
	} else {
		m.Nodes = append(slices.Clip(m.Nodes), r.ID)
	}
	own, ok := c.statDelta(ctx, m, key, base)
	if !ok {
		return build.TreePowerEntry{}, false
	}
	if taken {
		own = -own
	}
	total := own
	if len(r.Nodes) > 1 {
		m.Nodes = append(m.Nodes, r.Nodes[1:]...)
		total, ok = c.statDelta(ctx, m, key, base)
		if !ok {
			return build.TreePowerEntry{}, false
		}
	}
	if math.Abs(own) < 0.000001 && math.Abs(total) < 0.000001 {
		return build.TreePowerEntry{}, false
	}
	return powerEntry(r.ID, r.Name, r.Kind, taken, r.Points, own, total), true
}

func (c *Calculator) statDelta(ctx context.Context, m build.Model, key string, base float64) (float64, bool) {
	after, err := c.evaluate(ctx, m, calculation.Result{Stats: map[string]float64{}})
	v, known := after.Stats[key]
	return v - base, err == nil && known
}

func powerEntry(id int, name, kind string, taken bool, points int, own, total float64) build.TreePowerEntry {
	perPoint := total / float64(max(1, points))
	return build.TreePowerEntry{ID: uint32(id), Name: name, Kind: kind, Allocated: taken, Distance: uint32(points), Power: own, PathPower: perPoint, PowerText: fmt.Sprintf("%+.6g", own), PathPowerText: fmt.Sprintf("%+.6g", perPoint)}
}
