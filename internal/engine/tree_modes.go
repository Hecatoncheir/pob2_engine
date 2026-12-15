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
	if (p.Branch != "" && !weaponMastery(p.ID)) || p.Kind == "Socket" {
		return build.AllocationCommon
	}
	return mode
}

func pathSeekerStart(m build.Model) int {
	name := ""
	switch m.Config["warriorStart"].Value {
	case "true":
		name = "Warrior"
	case "false":
		name = "Sorceress"
	default:
		return 0
	}
	classes, err := native.Classes()
	if err != nil {
		return 0
	}
	for _, c := range classes {
		if c.Name == name {
			return c.Start
		}
	}
	return 0
}

func allocationRoute(m build.Model, p native.Position, mode build.TreeAllocationMode) (native.Route, error) {
	switch mode {
	case "", build.AllocationCommon, build.AllocationWeaponSet1, build.AllocationWeaponSet2, build.AllocationWeaponSet3:
	default:
		return native.Route{}, fmt.Errorf("неверный режим распределения %q", mode)
	}
	if mode == build.AllocationWeaponSet3 && !m.HasThirdWeaponSet() {
		return native.Route{}, fmt.Errorf("третий набор требует узел 50042")
	}
	mode = routeMode(p, mode)
	blocked := map[int]bool{}
	for key, assigned := range m.PassiveAllocations {
		if assigned != mode {
			id, _ := strconv.Atoi(key)
			blocked[id] = true
		}
	}
	return native.HoverRouteFrom(m.Class, m.AscendancyID, m.Nodes, p, blocked, pathSeekerStart(m))
}

func eligibleNodes(m build.Model) map[int]bool {
	out := make(map[int]bool, len(m.Nodes))
	for _, id := range m.Nodes {
		p, err := native.Lookup(m.Class, m.AscendancyID, id)
		if err != nil || p.Locked || p.Kind == "ClassStart" || p.Kind == "AscendClassStart" {
			continue
		}
		if m.PassiveAllocations[strconv.Itoa(id)] != "" && ((p.Branch != "" && !weaponMastery(id)) || p.Kind == "Socket") {
			continue
		}
		if p.Branch == "Duelist1" {
			if gem := native.WarbandGem(id); gem != "" && grantedGroup(m, gem) == 0 {
				continue
			}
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
	counts := []int{int(stats["PassivePoints"]), 0, 0, int(stats["AscendancyPoints"]), 0}
	for id, mode := range m.PassiveAllocations {
		n, _ := strconv.Atoi(id)
		if weaponMastery(n) {
			continue
		}
		set := mode.Weapon()
		if set == 0 {
			continue
		}
		if set == m.WeaponSet {
			counts[0]--
		}
		counts[weaponCounter(set)]++
	}
	if !m.HasThirdWeaponSet() {
		return counts[:4]
	}
	return counts
}

// Индекс 3 занят очками восхождения.
func weaponCounter(set int) int {
	if set == 3 {
		return 4
	}
	return set
}
