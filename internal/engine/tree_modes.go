package engine

import (
	"fmt"
	"maps"
	"strconv"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Общий путь должен сохраняться при смене набора. Связь между двумя
// разными наборами не может служить продолжением ни одного из них.
func canContinue(m build.Model, from, to int) bool {
	parent := m.PassiveAllocations[strconv.Itoa(from)]
	return parent == "" || parent == m.PassiveAllocations[strconv.Itoa(to)]
}

func routeMode(p native.Position, mode build.TreeAllocationMode) build.TreeAllocationMode {
	if p.Branch != "" || p.Kind == "Socket" {
		return build.AllocationCommon
	}
	return mode
}

func allocationRoute(m build.Model, p native.Position, mode build.TreeAllocationMode) (native.Route, error) {
	switch mode {
	case "", build.AllocationCommon, build.AllocationWeaponSet1, build.AllocationWeaponSet2:
	default:
		return native.Route{}, fmt.Errorf("неверный режим распределения %q", mode)
	}
	mode = routeMode(p, mode)
	blocked := map[int]bool{}
	for key, assigned := range m.PassiveAllocations {
		if assigned != mode {
			id, _ := strconv.Atoi(key)
			blocked[id] = true
		}
	}
	return native.HoverRoute(m.Class, m.AscendancyID, m.Nodes, p, blocked)
}

func eligibleNodes(m build.Model) map[int]bool {
	out := make(map[int]bool, len(m.Nodes))
	for _, id := range m.Nodes {
		p, err := native.Lookup(m.Class, m.AscendancyID, id)
		if err != nil || p.Locked || p.Kind == "ClassStart" || p.Kind == "AscendClassStart" {
			continue
		}
		if m.PassiveAllocations[strconv.Itoa(id)] != "" && (p.Branch != "" || p.Kind == "Socket") {
			continue
		}
		out[id] = true
	}
	return out
}

// Для расчёта и подсказок используем связанную часть. Сам документ сохраняем целиком.
func (c *Calculator) connected(m build.Model) (build.Model, []int) {
	class, err := c.class(m.ClassID)
	if err != nil || len(m.Nodes) == 0 {
		return m, nil
	}
	seen := c.reachable(m, class.Start, 0)
	original := m.Nodes
	m.Nodes = make([]int, 0, len(original))
	m.PassiveAllocations = maps.Clone(m.PassiveAllocations)
	var detached []int
	for _, id := range original {
		if seen[id] {
			m.Nodes = append(m.Nodes, id)
			continue
		}
		detached = append(detached, id)
		delete(m.PassiveAllocations, strconv.Itoa(id))
	}
	return m, detached
}

func pointCounts(m build.Model, stats map[string]float64) []int {
	counts := []int{int(stats["PassivePoints"]), 0, 0, int(stats["AscendancyPoints"])}
	for _, mode := range m.PassiveAllocations {
		if mode == build.AllocationWeaponSet1 {
			counts[1]++
		}
		if mode == build.AllocationWeaponSet2 {
			counts[2]++
		}
	}
	if m.WeaponSet == 1 || m.WeaponSet == 2 {
		counts[0] -= counts[m.WeaponSet]
	}
	return counts
}
