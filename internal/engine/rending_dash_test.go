package engine

import (
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func TestUniqueRendingDashSingleSwordHit(t *testing.T) {
	w, m := maceBuild(t)
	w.Items = append(w.Items,
		baseItem{Name: "Commander Sword", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
			ID: "Metadata/Items/Weapons/OneHandWeapons/OneHandSwords/FourOneHandSword12", Weapon: [4]int{100, 100, 1000, 500},
		}},
		baseItem{Name: "Twilight Longsword", Slots: []string{"Weapon 1"}, Item: clientmeta.Item{
			ID: "Metadata/Items/Weapons/TwoHandWeapons/TwoHandSwords/FourTwoHandSword12", Weapon: [4]int{100, 100, 1000, 500},
		}},
	)
	g := rotationGem("UniqueSkillGemRendingDash", 10)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config["hitChance"] = build.ConfigValue{Value: "100"}
	m.Config["critChance"] = build.ConfigValue{Value: "0"}

	m.Items[0].Raw = "Commander Sword"
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 119, "AverageDamage": 119, "RendingDashHits": 1,
		"ManaCost": 39, "Cooldown": 4.6, "SkillRadius": 12, "RendingDashRangeMetres": 9,
		"RendingDashWindMorePct": 400, "RendingDashWindsPerUse": 50, "RendingDashBloodToLifeLossPct": 50,
	})
	m.Items[0].Raw = "Twilight Longsword"
	m.Groups[0].Gems[0].Level = 20
	m.Groups[0].Gems[0].Quality = 20
	checkValues(t, modelResult(t, w, m), map[string]float64{
		"AttackDamagePct": 217, "AverageDamage": 217, "RendingDashHits": 1,
		"ManaCost": 92, "Cooldown": 4.1, "SkillRadius": 16,
	})
	m.Items[0].Raw = "Wooden Club"
	if r := modelResult(t, w, m); r.Stats["AttackDamagePct"] > 0 || r.Stats["RendingDashHits"] > 0 {
		t.Fatal("Одноручная булава прошла проверку меча")
	}
	m.Items[0].Raw = "Commander Sword"
	m.Groups[0].Gems[0].StatSet = 2
	if r := modelResult(t, w, m); r.Stats["AttackDamagePct"] > 0 || r.Stats["RendingDashHits"] > 0 {
		t.Fatal("Рассчитана отсутствующая часть рывка")
	}
}

func TestRendingDashBloodInWindow(t *testing.T) {
	w, m := worldcutterBuild(t)
	g := rotationGem("SkillGemRendingDash", 10)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config["initialBloodLoss"] = build.ConfigValue{Value: "400"}
	m.Config["enemyMaxLife"] = build.ConfigValue{Value: "1000"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Group1Uses": 1, "BloodLossConsumed": 400, "RendingDashLifeLoss": 100 * (2 - .8/.9), "RendingDashLifeLossPending": 100*.8/.9 - 40})
	if r.Stats["FullDPS"] <= 0 {
		t.Fatal("Нет удара в ротации")
	}
	m.Config["hitChance"] = build.ConfigValue{Value: "0"}
	if modelResult(t, w, m).Stats["BloodLossConsumed"] != 0 {
		t.Fatal("Промах потратил кровь")
	}
}

func TestRendingWindSeries(t *testing.T) {
	f := &fight{seconds: 4, winds: &windSeries{damage: 100, count: 15, interval: .1}}
	w := &f.rewards.wind
	hit := &damageGroup{id: "WindBlades", automatic: true}
	hit.damage.Stats = map[string]float64{"HitChance": 100, "AverageDamage": 1, "PhysicalAverage": 1}
	w.owner = &childAttack{hit: hit}
	f.now = .41
	f.addDiskWinds()
	if w.activate(f, 400) != 5 || hit.weight != 500 {
		t.Fatalf("Первая серия %v", hit.weight)
	}
	f.now = 1.4
	f.addDiskWinds()
	f.now = 3.41
	w.release(f)
	if w.activated != 15 || hit.weight != 700 {
		t.Fatalf("Активированные рывком клинки посчитаны дважды %v", hit.weight)
	}
}

func TestRendingDashCull(t *testing.T) {
	w, m := worldcutterBuild(t)
	g := rotationGem("SkillGemRendingDash", 10)
	w.Gems = []gem{{ID: g.ID}}
	m.Groups[0].Gems = []build.Gem{g}
	m.Config["enemyRare"] = build.ConfigValue{Value: "true"}
	m.Config["enemyLifePct"] = build.ConfigValue{Value: "10"}
	m.Config["enemyMaxLife"] = build.ConfigValue{Value: "10000"}
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "2"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"CullThresholdPct": 10, "FrenzyChargesGained": 2})
}
