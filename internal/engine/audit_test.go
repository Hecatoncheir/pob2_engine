package engine

import "testing"

func TestAuditReference(t *testing.T) {
	r := AuditReport{Stats: map[string]float64{"Life": 999, "Mana": 0, "Dex": -10}}
	r.compare(AuditInput{})
	if r.Status != "uncompared" {
		t.Fatal("нет эталона")
	}
	in := AuditInput{Expected: map[string]float64{"Life": 1000, "Mana": 0, "FireResist": 0, "Dex": -11}, Relative: 0.001}
	r.compare(in)
	if r.Status != "different" || r.Matched != 2 || r.Differences["FireResist"].Reason != "missing" || r.Differences["Dex"].Delta != 1 {
		t.Fatal(r)
	}
	delete(in.Expected, "FireResist")
	in.Absolute = 1
	r.compare(in)
	if r.Status != "match" || r.Matched != 3 || len(r.Differences) != 0 {
		t.Fatal(r)
	}
}
