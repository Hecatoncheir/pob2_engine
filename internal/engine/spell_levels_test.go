package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestItemSpellLevels(t *testing.T) {
	w, m := supportModel(t)
	w.Gems[0].Damage[15] = []any{"cold", 100.0, 170.0}
	m.Items = []build.Item{{ID: 1, Raw: "Brimmed Helm\n+2 to Level of all Spell Skills\n+3 к уровню всех камней умений чар холода\n+4 to Level of all Lightning Spell Skills"}}
	m.Slots = map[string]int{"Helmet": 1}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SpellLevelBonus": 5, "EffectiveGemLevel": 15, "base.cold.max": 170, "BaseManaCost": float64(clientmeta.Level(frostboltID, 15).Mana)})
	if m.Groups[0].Gems[0].Level != 10 {
		t.Fatal("Изменён исходный уровень")
	}
	delete(m.Slots, "Helmet")
	checkValues(t, modelResult(t, w, m), map[string]float64{"base.cold.max": 56})
}

func TestSpellPropertyFilters(t *testing.T) {
	w, _ := supportModel(t)
	for _, tc := range []struct{ id, en, ru string }{
		{"SkillGemFireball", "Fire Spell", "чар огня"},
		{"SkillGemFrostbolt", "Cold Spell", "чар холода"},
		{"SkillGemArc", "Lightning Spell", "чар молнии"},
		{"SkillGemEssenceDrain", "Chaos Spell", "чар хаоса"},
		{"SkillGemBonestorm", "Physical Spell", "физических чар"},
	} {
		item := w.parseItem("Brimmed Helm\n+2 to Level of all " + tc.en + " Skills\n+3 к уровню всех камней умений " + tc.ru + "\n+1 к уровню всех чар\n+4 to Level of all Corrupted Spell Skill Gems")
		if len(item.unknown) > 0 {
			t.Fatal(item.unknown)
		}
		g := rotationGem(tc.id, 10)
		if n := spellLevelBonus(g, item.mods); n != 6 {
			t.Errorf("%s, получено %d", tc.id, n)
		}
		g.Corrupted = true
		if n := spellLevelBonus(g, item.mods); n != 10 {
			t.Errorf("Осквернённый камень %s, получено %d", tc.id, n)
		}
		if n := spellLevelBonus(rotationGem("SkillGemLightningArrow", 10), item.mods); n != 0 {
			t.Fatal("Заклинания повысили уровень атаки")
		}
	}
}

func TestChronomancerEquipment(t *testing.T) {
	w, m := supportModel(t)
	for _, line := range []string{"Flasks gain 0.3 charges per Second\nYou cannot be Chilled or Frozen", "Флаконы получают зарядов в секунду: 0,3\nНе может быть охлажден или заморожен"} {
		m.Items = []build.Item{{ID: 1, Raw: "Brimmed Helm\n" + line}}
		m.Slots = map[string]int{"Helmet": 1}
		checkValues(t, modelResult(t, w, m), map[string]float64{"LifeFlaskChargesPerSecond": .3, "ManaFlaskChargesPerSecond": .3, "ChillImmune": 1, "FreezeImmune": 1})
	}
}

func TestSocketedCurseSpellLevels(t *testing.T) {
	for _, id := range []string{"SkillGemBlasphemy", "SkillGemCastCurseOnBlock"} {
		t.Run(id, func(t *testing.T) {
			w, m := rotationModel(t)
			meta := rotationGem(id, 10)
			curse := rotationGem("SkillGemFlammability", 7)
			w.Gems = append(w.Gems, gem{ID: meta.ID}, gem{ID: curse.ID})
			m.Groups = []build.Group{{Enabled: true, Gems: []build.Gem{meta, curse}}, {Enabled: true, Gems: []build.Gem{rotationGem("SkillGemFireball", 7)}}}
			m.MainGroup = 2
			m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "blockRate": {Value: "2"}, "enemyDistance": {Value: "0.5"}, "rotationSeconds": {Value: "10"}}
			m.Items = []build.Item{{ID: 1, Raw: "Brimmed Helm\n+3 to Level of all Spell Skills"}}
			m.Slots = map[string]int{"Helmet": 1}
			equipped := modelResult(t, w, m)
			delete(m.Slots, "Helmet")
			m.Groups[1].Gems[0].Level = 10
			plain := modelResult(t, w, m)
			m.Groups[0].Gems[1].Level = 10
			manual := modelResult(t, w, m)
			if manual.Stats["FullDPS"] == plain.Stats["FullDPS"] {
				t.Fatal("Уровень вложенного проклятия не изменил урон")
			}
			checkValues(t, equipped, map[string]float64{"FullDPS": manual.Stats["FullDPS"], "RotationManaSpent": manual.Stats["RotationManaSpent"]})
		})
	}
}
