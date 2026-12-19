package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestBlasphemyUsesSocketedCurse(t *testing.T) {
	w, m := rotationModel(t)
	a, b := rotationGem("SkillGemBlasphemy", 10), rotationGem("SkillGemFlammability", 10)
	w.Gems = append(w.Gems, gem{ID: a.ID}, gem{ID: b.ID})
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{a, b}})
	m.Groups[0].Gems[0] = rotationGem("SkillGemFireball", 10)
	m.Config = map[string]build.ConfigValue{"campaignSpirit": {Value: "100"}, "enemyDistance": {Value: "0.5"}, "igniteChance": {Value: "0"}}
	on := modelResult(t, w, m)
	// Проклятие уровня 10 даёт 26, а связанное действие ауры уменьшает эффект на 46%.
	checkValues(t, on, map[string]float64{"SpiritReserved": 60, "ActiveCurses": 1, "FlammabilityPlayerMagnitude": 14, "BlasphemyRadiusMetres": 1})
	if on.Stats["FlammabilityPlayerManaCost"] != 0 || on.Stats["FlammabilityPlayerDelay"] != 0 {
		t.Error("Аура не должна требовать отдельного сотворения")
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3"}
	off := modelResult(t, w, m)
	if off.Stats["ActiveCurses"] != 0 || off.Stats["FullDPS"] >= on.Stats["FullDPS"] {
		t.Error("Расстояние не меняет действие проклятия")
	}
	m.Config["enemyDistance"] = build.ConfigValue{Value: "0.5"}
	m.Groups[1].Gems[0].Level = 20
	m.Groups[1].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{"FlammabilityPlayerMagnitude": 15, "SpiritReserved": 55})
	m.Groups[1].Gems[1].Enabled = false
	none := modelResult(t, w, m)
	if none.Stats["SpiritReserved"] != 0 || none.Stats["ActiveCurses"] != 0 {
		t.Error("Выключенное проклятие изменяет резерв или цель")
	}
	m.Groups[1].Gems[1].Enabled = true
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "20"}
	if modelResult(t, w, m).Stats["ActiveCurses"] > 0 {
		t.Error("Проклятие при нехватке духа")
	}
}
