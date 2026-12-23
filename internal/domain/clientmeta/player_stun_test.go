package clientmeta

import "testing"

func TestPlayerStunDurationFromClient(t *testing.T) {
	if ClientBuild() != "27615557" || PlayerStunDuration() != 3 {
		t.Fatalf("Снимок %s, базовая длительность %g с", ClientBuild(), PlayerStunDuration())
	}
}
