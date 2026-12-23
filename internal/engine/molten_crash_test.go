package engine

import (
	"math"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestMoltenCrashImpact(t *testing.T) {
	w, m := formBuild(t, "MoltenCrash", 10, 0)
	w.Items[1].Name = "Ashbark Talisman"
	w.Items[1].Item.ID = "Metadata/Items/Weapons/TwoHandWeapons/Talismans/Talisman3Endgame"
	m.Items[0].Raw = "Rarity: UNIQUE\nFury of the King\nAshbark Talisman"
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}
	m.Config["useEnemyArmour"] = build.ConfigValue{Value: "false"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2"}
	// GrantedEffectsPerLevel 27615557: 246% и 490%, добавлено 650 мс.
	for _, sample := range []struct {
		level int
		ratio float64
	}{{10, 246}, {20, 490}} {
		m.Groups[0].Gems[0].Level = sample.level
		r := modelResult(t, w, m)
		// Правило attack_mean округляет обе границы до усреднения.
		low, high := math.Round(8*sample.ratio/100), math.Round(13*sample.ratio/100)
		checkValues(t, r, map[string]float64{
			"AttackDamagePct": sample.ratio,
			"AttackSeconds":   1.45,
			"Group1Uses":      1,
			"Group1Strikes":   2,
			"FissuresCreated": 2,
			"FullDPS":         (low + high) / 2,
		})
	}
}

func TestMoltenCrashRequiresGrantedSkill(t *testing.T) {
	w, m := formBuild(t, "MoltenCrash", 10, 0)
	r := modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 || r.Stats["Group1Strikes"] != 0 {
		t.Fatal("Обычный талисман не даёт это умение")
	}
	for _, issue := range r.Issues {
		if issue.Code == "missing" && strings.Contains(issue.Message, "Ярость Хозяина") {
			return
		}
	}
	t.Fatal("Нет сообщения об источнике умения", r.Issues)
}

func TestMoltenCrashRequiresTalisman(t *testing.T) {
	w, m := formBuild(t, "MoltenCrash", 10, 0)
	m.Items[0].Raw = "Wooden Club"
	r := modelResult(t, w, m)
	if r.Stats["FullDPS"] != 0 || r.Stats["Group1Strikes"] != 0 {
		t.Fatal("Удар с булавой не должен наносить урон")
	}
	for _, issue := range r.Issues {
		if strings.Contains(issue.Message, "требуется талисман") {
			return
		}
	}
	t.Fatal("Нет сообщения о талисмане", r.Issues)
}
