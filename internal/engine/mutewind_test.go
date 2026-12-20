package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestMutewindDurabilityAndQuality(t *testing.T) {
	w, m := perforateModel(t)
	g := build.Gem{ID: "Metadata/Items/Gems/SkillGemTempestOfTheMutewind", Level: 10, Enabled: true}
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MutewindDurability": 10, "MutewindSlamHitCost": 2, "MutewindMaxSlamsNoOtherHits": 5, "MutewindSlamDelaySeconds": .3, "MutewindQualityColdPct": 0})
	for _, issue := range r.Issues {
		if issue.Code == "unsupported" || issue.Path == "config.objectProjectileGroup" {
			t.Fatal("Без снарядов не нужен внешний источник", issue)
		}
	}
	m.Groups[0].Gems[0].Quality = 20
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"MutewindQualityColdPct": 10, "MutewindMaxSlamsNoOtherHits": 5})
	if r.Stats["FullDPS"] > 0 {
		t.Fatal("Параметры бури не должны создавать попадания без модели событий")
	}
}

func TestMutewindCopyReach(t *testing.T) {
	w, m := arrowModel(t, "PoisonBurstArrow")
	const id = "Metadata/Items/Gems/SkillGemTempestOfTheMutewind"
	w.Gems = append(w.Gems, gem{ID: id})
	m.Groups = append([]build.Group{{Enabled: true, Gems: []build.Gem{{ID: id, Level: 10, Enabled: true}}}}, m.Groups...)
	m.Config = map[string]build.ConfigValue{
		"rotationSeconds": {Value: "4"}, "objectProjectileRate": {Value: "1"},
		"objectProjectileGroup": {Value: "2"},
	}
	for _, tc := range []struct {
		distance      string
		direct, blast float64
	}{{"6", 3, 3}, {"6.01", 0, 3}, {"7", 0, 3}, {"7.01", 0, 0}} {
		t.Run(tc.distance, func(t *testing.T) {
			m.Config["mutewindCopyDistance"] = build.ConfigValue{Value: tc.distance}
			s := modelResult(t, w, m).Stats
			if s["MutewindCopyRange"] != 6 || s["Group1MutewindProjectileCopyStrikes"] != tc.direct || s["Group1MutewindTempestSnowballPlayerStrikes"] != tc.blast {
				t.Fatal("Проверьте дальность копии и область взрыва", s["MutewindCopyRange"], s["Group1MutewindProjectileCopyStrikes"], s["Group1MutewindTempestSnowballPlayerStrikes"])
			}
		})
	}
}

func TestMutewindRequiresUnambiguousSource(t *testing.T) {
	a := &damageGroup{id: fireballID, index: 2}
	a.damage.Stats = map[string]float64{"AverageDamage": 1}
	b := *a
	b.index = 3
	p := rotationPlan{manual: []*damageGroup{a, &b}}
	if p.externalShot(0) != nil || p.externalShot(2) != a || p.externalShot(3) != &b || p.externalShot(1) != nil {
		t.Fatal("Некорректный выбор источника снаряда")
	}
	b.automatic = true
	if p.externalShot(0) != a || p.externalShot(3) != nil {
		t.Fatal("Принят автоматический источник")
	}
}

func TestMutewindContactNeedsSource(t *testing.T) {
	w, m := maceBuild(t)
	g := rotationGem("SkillGemTempestOfTheMutewind", 10)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "5.5"}, "objectProjectileRate": {Value: "10"}}
	r := modelResult(t, w, m)
	if r.Stats["MutewindDurabilityUsed"] != 0 || r.Stats["Group1MutewindTempestSnowballPlayerTriggers"] != 0 || r.Stats["FullDPS"] != 0 {
		t.Fatal("Без источника создано попадание")
	}
	for _, issue := range r.Issues {
		if issue.Code == "missing" && issue.Path == "config.objectProjectileGroup" {
			return
		}
	}
	t.Fatal("Не указан недостающий источник", r.Issues)
}

func TestMutewindDurabilitySupport(t *testing.T) {
	w, m := maceBuild(t)
	g := rotationGem("SkillGemTempestOfTheMutewind", 10)
	support := build.Gem{ID: "Metadata/Items/Gem/SupportGemDurability", Level: 1, Enabled: true}
	long := rotationGem("SupportGemPersistence", 1)
	w.Gems = []gem{{ID: g.ID}, {ID: support.ID, Support: true}, {ID: long.ID, Support: true}}
	m.Groups[0].Gems = []build.Gem{g, support, long}
	m.Config = map[string]build.ConfigValue{"rotationSeconds": {Value: "5.5"}, "slamEventRate": {Value: "10"}, "objectRecallSeconds": {Value: "4"}}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"ObjectDuration": 4, "MutewindDurability": 12, "MutewindMaxSlamsNoOtherHits": 6, "MutewindDurabilityUsed": 12, "MutewindSlams": 6, "Group1MutewindTempestSnowballPlayerTriggers": 6, "ThrownWeaponSeconds": .6, "ThrownRecalls": 0})
	delete(m.Config, "objectRecallSeconds")
	checkValues(t, modelResult(t, w, m), map[string]float64{"ObjectDuration": 13})
}
