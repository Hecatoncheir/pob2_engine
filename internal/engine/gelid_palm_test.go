package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func gelidPalmBuild(t *testing.T) (*Workbench, build.Model) {
	t.Helper()
	w, m := cracklingPalmBuild(t)
	m.Class, m.Ascendancy, m.AscendancyID = "Monk", "Martial Artist", 1
	m.Nodes = []int{44683, 11495, 52295, 39595}
	g := rotationGem("SkillGemGelidPalm", 10)
	w.Gems[1] = gem{ID: g.ID}
	m.Groups[1].Gems[0] = g
	return w, m
}

func TestGelidPalmTriggersFromTransformedThunderfist(t *testing.T) {
	w, m := gelidPalmBuild(t)
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 47, "ColdAverage": 45, "AverageDamage": 46.5,
		"ColdHitFreezePct": 50, "GelidPalmLimit": 5, "GelidPalmWindowSeconds": .5,
		"Group2Strikes": 5, "FullDPS": 78.125,
	})
	m.Groups[1].Gems[0].Level = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 73, "ColdAverage": 181, "AverageDamage": 183.5,
		"Group2Strikes": 5, "FullDPS": 292.1875,
	})
}

func TestGelidPalmNeedsStonefistAndUnarmed(t *testing.T) {
	w, m := gelidPalmBuild(t)
	m.Nodes = []int{44683, 11495}
	if _, ok := modelResult(t, w, m).Stats["AttackDamagePct"]; ok {
		t.Fatal("Обычные Кулаки грома без узла не даруют Ледяную длань")
	}
	w, m = gelidPalmBuild(t)
	m.Slots["Weapon 1"] = 1
	if _, ok := modelResult(t, w, m).Stats["AttackDamagePct"]; ok {
		t.Fatal("С оружием ледяных разрядов быть не должно")
	}
}

func TestStonefistReplacesCracklingPalm(t *testing.T) {
	w, m := gelidPalmBuild(t)
	g := rotationGem("SkillGemCracklingPalm", 10)
	w.Gems[1] = gem{ID: g.ID}
	m.Groups[1].Gems[0] = g
	if _, ok := modelResult(t, w, m).Stats["AttackDamagePct"]; ok {
		t.Fatal("Преобразованные Кулаки грома дают Ледяную длань")
	}
}
