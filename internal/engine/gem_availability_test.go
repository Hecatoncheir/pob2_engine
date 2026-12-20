package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestUnavailableGemsNotOffered(t *testing.T) {
	w, m := supportModel(t)
	for _, g := range []gem{
		{Name: "Catharsis", Description: "Disabled, does nothing."},
		{Name: "Coming Soon"}, {Name: "Removed Skill"}, {Name: "[DNT] Secret"}, {Name: "Test", Description: "DNT-UNUSED Supports attacks."},
	} {
		g.ID, g.Support, g.Levels = rapidID, true, []int{1}
		w.Gems = []gem{g}
		w.unavailable = unavailableGems(w.Gems)
		if len(w.gemEntries("supports")) != 0 || len(w.matchingSupports(m.Groups[0].Gems, nil)) != 0 || w.supportCandidate(m.Groups[0].Gems, g.ID, nil).Compatible {
			t.Errorf("Служебная поддержка %q предложена для выбора", g.Name)
		}
		if _, err := w.characterGem(characterItem{TypeLine: g.ID}); err == nil {
			t.Errorf("Импортирована недоступная поддержка %q", g.Name)
		}
	}
}

func TestUnavailableGemDoesNotAffectRotation(t *testing.T) {
	w, m := supportModel(t)
	base := modelResult(t, w, m)
	w.Gems = append(w.Gems, gem{ID: rapidID, Support: true, Name: "Coming Soon"})
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: rapidID, Enabled: true, Level: 1})
	w.unavailable = unavailableGems(w.Gems)
	r := modelResult(t, w, m)
	if r.Stats["FullDPS"] != base.Stats["FullDPS"] || len(r.Issues) <= len(base.Issues) {
		t.Error("Служебная поддержка изменила урон или нет диагностики")
	}
	for i := range w.Gems {
		if w.Gems[i].ID == frostboltID {
			w.Gems[i].Name = "[DNT-UNUSED] Frostbolt"
		}
	}
	w.unavailable = unavailableGems(w.Gems)
	r = modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 || !m.Groups[0].Gems[0].Enabled || !m.Groups[0].Gems[1].Enabled {
		t.Error("Начислен урон или изменена исходная сборка")
	}
}

// Формулу из параметров проверяем отдельно от доступности записи в клиенте.
func TestAmbushingBonusRequiresAvailableSupport(t *testing.T) {
	w, m := supportModel(t)
	const id = "Metadata/Items/Gem/SupportGemSurpriseAttack"
	w.Gems = append(w.Gems, gem{ID: id, Support: true})
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: id, Level: 1, Enabled: true})
	m.Config = map[string]build.ConfigValue{"ambushing": {Value: "true"}}
	checkValues(t, modelResult(t, w, m), map[string]float64{"CritBonus": 150})
	w.unavailable = unavailableGems([]gem{{ID: id, Name: "[DNT] Surprise Attack"}})
	checkValues(t, modelResult(t, w, m), map[string]float64{"CritBonus": 100})
}
