package clientmeta

import "testing"

func TestPlayerStunDurationFromClient(t *testing.T) {
	if ClientBuild() != "27491293" || PlayerStunDuration() != 3 {
		t.Fatalf("Снимок %s, базовая длительность %g с", ClientBuild(), PlayerStunDuration())
	}
}
