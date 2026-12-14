package engine

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestLeaguePlanConflictBlocksCopy(t *testing.T) {
	c, b := leagueTest(t)
	const valid = `{"schema":1,"class":"Sorceress","tree":"1.0.0","steps":[{"level":1,"nodes":[54447]},{"level":2,"nodes":[54447]}`
	payload := valid + `]}`
	original := b.XML
	for _, plan := range []string{payload, valid + `,{"level":3,"nodes":[999999]}]}`, strings.Replace(payload, "Sorceress", "Witch", 1), strings.Replace(payload, `"schema":1`, `"schema":2`, 1), payload + "{}"} {
		b.XML = original + "\n<!-- PoB II progression: " + base64.StdEncoding.EncodeToString([]byte(plan)) + " -->"
		r, err := c.CompareLeague(t.Context(), b, nil)
		if err != nil {
			t.Fatal(err)
		}
		if plan == payload {
			if len(r.Copy) == 0 || r.Preview == "" || r.ProgressionSteps != 2 {
				t.Fatal(r.Conflicts)
			}
		} else if r.Preview != "" || r.Copy != nil || len(r.Conflicts) == 0 {
			t.Fatal("выдано разрешение на перенос при конфликте")
		}
	}
}
