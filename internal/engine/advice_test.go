package engine

import "testing"

func TestEquipmentNeeds(t *testing.T) {
	var req [3]int
	mergeRequirements(&req, [3]int{21, 10, 0}, -10)
	mergeRequirements(&req, [3]int{0, 6, 40}, 20)
	if req != [3]int{18, 9, 48} {
		t.Fatal(req)
	}
}
