package engine

import (
	"encoding/json"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestImportedSocketMarkers(t *testing.T) {
	for _, tc := range []struct {
		raw       string
		count     int
		malformed bool
	}{
		{"", -1, false}, {"null", -1, false}, {"[]", 0, false}, {`["W","W"]`, 2, false}, {`[null]`, -1, true}, {`["X"]`, -1, true},
	} {
		got, err := (characterItem{GemSockets: json.RawMessage(tc.raw)}).socketCount()
		if (err != nil) != tc.malformed || (got == nil) != (tc.count < 0) || got != nil && *got != tc.count {
			t.Fatal(tc, got, err)
		}
	}
}
func TestSupportSocketCapacity(t *testing.T) {
	w, _ := supportModel(t)
	zero := 0
	one := 1
	gems := []build.Gem{{ID: frostboltID, SupportSockets: &one}, {ID: rapidID, Enabled: false}}
	slots := knownSockets(gems)
	if !fullSockets(gems) || slots.SupportCount != 1 || slots.EnabledSupportCount != 0 || *slots.Capacity != 1 {
		t.Fatal(slots)
	}
	if w.supportCandidate(gems, controlledID, nil).ReasonCode != "NO_FREE_SOCKET" {
		t.Fatal("Отключённый камень всё ещё занимает ячейку")
	}
	gems[0].SupportSockets = &zero
	if !fullSockets(gems[:1]) || knownSockets(gems[:1]).SupportsAllowed {
		t.Fatal("Нет открытых ячеек")
	}
	gems[0].SupportSockets = nil
	if fullSockets(gems) || knownSockets(gems) != nil {
		t.Fatal("Вместимость неизвестна")
	}
}
