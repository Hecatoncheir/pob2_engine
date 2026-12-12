package engine

import (
	"fmt"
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

func allocationRoute(m build.Model, p native.Position, mode build.TreeAllocationMode) (native.Route, error) {
	switch mode {
	case "", build.AllocationCommon, build.AllocationWeaponSet1, build.AllocationWeaponSet2:
	default:
		return native.Route{}, fmt.Errorf("неверный режим распределения %q", mode)
	}
	if p.Branch != "" || p.Kind == "Socket" {
		mode = build.AllocationCommon
	}
	blocked := map[int]bool{}
	for key, assigned := range m.PassiveAllocations {
		if assigned != mode {
			id, _ := strconv.Atoi(key)
			blocked[id] = true
		}
	}
	return native.HoverRoute(m.Class, m.AscendancyID, m.Nodes, p, blocked)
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
