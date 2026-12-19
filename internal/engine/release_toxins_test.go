package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func releaseToxinsModel(t *testing.T, trap string) (*Workbench, build.Model) {
	t.Helper()
	w, m := trapModel(t, trap)
	w.Items = append(w.Items, baseItem{Name: "Urn Trap", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
		ID: "Metadata/Items/Weapons/TwoHandWeapons/Traps/FourTrap4", Weapon: [4]int{100, 100, 500, 1000},
	}})
	const id = "Metadata/Items/Gem/SkillGemReleaseToxins"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Items[0].Raw = "Urn Trap"
	g := build.Gem{ID: id, Enabled: true, Level: 10, Quality: 20}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{g}})
	m.MainGroup = 2
	return w, m
}

func TestReleaseToxinsUsesTrapEventAndCooldown(t *testing.T) {
	w, m := releaseToxinsModel(t, "ConcussiveTrap")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{
		"StoredUses": 1, "Cooldown": 4, "Group2Uses": 1, "Group2GasExplosions": 0,
		"ToxinsCloudBaseRadius": 20, "ToxinsCloudMaxRadius": 36,
		"GasExplosionAverage": 246,
	})
	if r.Stats["Group2CloudDPS"] <= 0 || r.Stats["Group2LinkedHitDPS"] != 0 {
		t.Fatal("Облако должно отравлять отдельно от урона взрыва")
	}
	m.Config["toxinsOnBurningGround"] = build.ConfigValue{Value: "true"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"Group2Uses": 1, "Group2GasExplosions": 1, "Group2CloudDPS": 0})

	m.Groups[0].Enabled = false
	r = modelResult(t, w, m)
	if r.Stats["Group2Uses"] > 0 || r.Stats["FullDPS"] > 0 {
		t.Fatal("Облако сработало без броска ловушки")
	}

	m.Groups[0].Enabled = true
	m.Items[0].Raw = "Clay Trap"
	r = modelResult(t, w, m)
	if r.Stats["Group2Uses"] > 0 || r.Stats["GasExplosionAverage"] > 0 {
		t.Fatal("Глиняная ловушка ошибочно даровала Высвобождение токсинов")
	}
}

func TestReleaseToxinsPrecedesFireTrapDetonation(t *testing.T) {
	w, m := releaseToxinsModel(t, "FireTrap")
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group2Uses": 1, "Group2GasExplosions": 1, "Group2LinkedHitDPS": 123})
	if r.Stats["Group2CloudDPS"] > 0 {
		t.Fatal("Облако продолжало отравлять после немедленного взрыва")
	}
}
