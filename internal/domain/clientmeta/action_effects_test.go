package clientmeta

import "testing"

func TestStaticEffects(t *testing.T) {
	for id, want := range map[string]map[string]float64{
		"Gem/SupportGemHeft":                {"maxPhysical": 30},
		"Gem/SupportGemBiddingTwo":          {"commandDamage": 30, "commandRecovery": 30},
		"Gems/SupportGemConcentratedEffect": {"areaMore": -50, "areaDamage": 30},
		"Gems/SupportGemGlaciation":         {"freezeGain": 50},
		"Gems/SupportGemDeepFreeze":         {"freezeTime": 50},
	} {
		r, ok := SupportFor("Metadata/Items/" + id)
		for stat, val := range want {
			if !ok || r.Effects[stat] != val {
				t.Fatal(id, r)
			}
		}
	}
	p := Part{Stats: map[string]float64{"freeze_duration_+%": 40, "unknown": 7}}
	for _, part := range []Part{p, {Stats: map[string]float64{"freeze_duration_+%": 40}, Flags: []string{"unknown"}}} {
		if staticEffects([]Chain{{Root: Action{Parts: []Part{part}}}}) != nil {
			t.Fatal("Частично распознанная поддержка")
		}
	}
}
