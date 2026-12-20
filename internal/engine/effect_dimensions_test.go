package engine

import (
	"math"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func TestQualityDimensionsAreLocal(t *testing.T) {
	g := build.Gem{Level: 10, Quality: 20, Enabled: true}
	part := clientmeta.Part{Stats: map[string]float64{areaRadius: 20, effectTime: 4000}}
	a := clientmeta.Action{Parts: []clientmeta.Part{{}, part}, Quality: map[string]float64{areaRadius: 200, effectTime: 50000, areaMore: 1000}}
	c := clientmeta.Chain{Linked: []clientmeta.Action{a}}
	r := calculation.Result{Stats: map[string]float64{}}
	r.Modifiers.Add("SkillArea", modifier.Increase, 20, "tree")
	r.Modifiers.Add("SkillDuration", modifier.Increase, 30, "tree")
	if !effectQuality(&r, g, c, "gem.1") {
		t.Fatal("Не распознано связанное действие")
	}
	actionDimensions(&r, g, a, "Test", true)
	if len(r.Stats) != 2 || math.Abs(r.Stats["TestPart2Radius"]-28.8) > 1e-8 || math.Abs(r.Stats["TestPart2EffectDurationMs"]-6500) > 1e-8 {
		t.Fatal(r.Stats)
	}
	if len(r.Modifiers) != 2 || part.Stats[areaRadius] != 20 {
		t.Fatal("Изменены исходные данные")
	}
	a.Quality["unknown"] = 1
	if effectQuality(&r, g, c, "gem.1") {
		t.Fatal("Неизвестный параметр ошибочно принят за рассчитанный")
	}
}

func TestQualityReservationSeparateGroups(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "100"}
	for i, name := range []string{"WarBanner", "DreadBanner", "DefianceBanner"} {
		g := build.Gem{ID: "Metadata/Items/Gem/SkillGem" + name, Level: 10, Enabled: true, Quality: i * 10}
		m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{g}})
	}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SpiritReserved": 87, "SpiritUnreserved": 13, "Group3ReservationQualityPct": 5, "Group4ReservationQualityPct": 10})
	m.Groups[2].Enabled = false
	checkValues(t, modelResult(t, w, m), map[string]float64{"SpiritReserved": 58})
}

func TestLegacyReservationQuality(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	m.Config["campaignSpirit"] = build.ConfigValue{Value: "164"}
	gems := []build.Gem{{ID: "Metadata/Items/Gems/SkillGemEnduringLegacyReservation", Enabled: true, Level: 10, Quality: 20}}
	for _, name := range []string{"WarBanner", "DefianceBanner", "DreadBanner"} {
		gems = append(gems, build.Gem{ID: "Metadata/Items/Gem/SkillGem" + name, Level: 10, Enabled: true})
	}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: gems})
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SpiritReserved": 164, "WarBannerPlayerDamage.attack": 10, "WarBannerPlayerSpeed.attack": 10, "WarBannerPlayerAuraRadiusMetres": 3.57, "DefianceBannerPlayerEvasion": 12, "FireResistMax": 76, "ManaFlaskChargesPerSecond": .2})
	gems[0].Quality = 0
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SpiritReserved": 180, "SpiritReservationDeficit": 16, "FireResistMax": 75})
	if r.Stats["WarBannerPlayerDamage.attack"] != 0 {
		t.Fatal("Аура действует при нехватке духа")
	}
	gems[1].Enabled = false
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"SpiritReserved": 120, "FireResistMax": 76})
	if r.Stats["WarBannerPlayerDamage.attack"] != 0 {
		t.Fatal("Отключённое знамя влияет на урон")
	}
}
