package engine

import (
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

func weaponSetCount(m build.Model) int {
	if m.HasThirdWeaponSet() {
		return 3
	}
	return 2
}

func setSuffix(set int) string {
	switch set {
	case 2:
		return " Swap"
	case 3:
		return " Third"
	}
	return ""
}

func slotSet(slot string) int {
	if strings.HasSuffix(slot, " Swap") {
		return 2
	}
	if strings.HasSuffix(slot, " Third") {
		return 3
	}
	return 1
}

func weaponMode(set int) build.TreeAllocationMode {
	switch set {
	case 2:
		return build.AllocationWeaponSet2
	case 3:
		return build.AllocationWeaponSet3
	}
	return build.AllocationWeaponSet1
}

func weaponMastery(id int) bool {
	switch id {
	case 8478, 13437, 18262, 18378, 32805, 46444, 49122:
		return true
	}
	return false
}

func hasMastery(m build.Model, set int) bool {
	for _, id := range m.Nodes {
		if !weaponMastery(id) {
			continue
		}
		mode := m.PassiveAllocations[strconv.Itoa(id)]
		if mode.Weapon() == set || mode.Weapon() == 0 {
			return true
		}
	}
	return false
}

// Не складываем два бесплатных мастерства в одном наборе. В импортированном
// документе без привязки одного мастерства оно относится к активному набору.
func validateWeaponSets(m build.Model, r *calculation.Result) build.Model {
	if !m.HasThirdWeaponSet() {
		if m.WeaponSet == 3 {
			diagnostic(r, "invalid", "weaponSet", "Без узла 50042 выбранный третий набор недоступен. Для расчёта использован первый.")
			m.WeaponSet = 1
		}
		return m
	}
	used := map[int]bool{}
	keep := make([]int, 0, len(m.Nodes))
	for _, id := range m.Nodes {
		if !weaponMastery(id) {
			keep = append(keep, id)
			continue
		}
		key := strconv.Itoa(id)
		set := m.PassiveAllocations[key].Weapon()
		if set == 0 {
			set = m.WeaponSet
		}
		if used[set] {
			diagnostic(r, "invalid", "tree."+key, fmt.Sprintf("Для набора %d выбрано несколько мастерств. Узел %d не учтён. Назначьте его другому набору.", set, id))
			m.PassiveAllocations = maps.Clone(m.PassiveAllocations)
			delete(m.PassiveAllocations, key)
			continue
		}
		used[set] = true
		r.Stats[fmt.Sprintf("Weapon%dMastery", set)] = float64(id)
		keep = append(keep, id)
	}
	m.Nodes = keep
	return m
}
