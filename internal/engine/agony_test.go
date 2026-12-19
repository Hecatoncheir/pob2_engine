package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestAgonyWindow(t *testing.T) {
	a := agonyState{hp: 1000, shield: 70, until: 12, fraction: .25}
	a.hit(1, 100)
	a.hit(11, 60)
	a.advance(11.9)
	if a.pending != 40 || a.lost != 0 || a.hp != 910 {
		t.Fatalf("До истечения эффекта %+v", a)
	}
	a.hit(12, 100)
	a.advance(24)
	if a.pending != 0 || a.lost != 40 || a.last != 12 || a.hp != 770 {
		t.Fatalf("Попадание на границе не должно войти в закончившееся окно %+v", a)
	}
}

func TestAgonyLethal(t *testing.T) {
	for _, tt := range []struct{ hp, loss, lethal float64 }{{125, 25, 1}, {110, 10, 1}, {100, 0, 0}} {
		a := agonyState{hp: tt.hp, until: 12, fraction: .25}
		a.hit(1, 100)
		a.hit(2, 60)
		a.advance(12)
		if a.lost != tt.loss || a.lethal != tt.lethal || a.hp != 0 || a.pending != 0 {
			t.Fatalf("Начальное здоровье %g, состояние %+v", tt.hp, a)
		}
	}
}

func TestAgonyRotation(t *testing.T) {
	w, m := rotationModel(t)
	skill := build.Gem{ID: "Metadata/Items/Gem/SkillGemAscendancyInevitableAgony", Enabled: true, Level: 10}
	w.Gems = append(w.Gems, gem{ID: skill.ID})
	m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{skill}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 10)}}}
	m.MainGroup = 1
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "10"}}
	r := modelResult(t, w, m)
	s := r.Stats
	if s["AgonyApplications"] != 1 || s["AgonyDuration"] != 12 || s["AgonyPending"] <= 0 || s["AgonyLifeLoss"] != 0 {
		t.Fatal("Проверить окно накопления", s["AgonyApplications"], s["AgonyDuration"], s["AgonyPending"], s["AgonyLifeLoss"], r.Issues)
	}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "13"}
	r = modelResult(t, w, m)
	if r.Stats["AgonyLifeLoss"] < s["AgonyPending"] || r.Stats["AgonyLastRelease"] != 12.7 || r.Stats["Group1DPS"] != 0 {
		t.Fatal("Проверить момент разрядки и повторный учёт", r.Stats["AgonyLifeLoss"], r.Stats["AgonyLastRelease"], r.Stats["Group1DPS"])
	}
	m.Groups[0].Enabled = false
	m.MainGroup = 2
	r = modelResult(t, w, m)
	if r.Stats["AgonyLifeLoss"] != 0 || r.Stats["AgonyPending"] != 0 {
		t.Fatal("Отключённый камень не должен накапливать попадания")
	}
}
