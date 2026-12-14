package engine

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func bladeModel(t *testing.T) (*Workbench, build.Model, map[string]float64) {
	t.Helper()
	var ref struct {
		Client, Tree, Formula, Gem string
		Level                      int
		Conditions                 map[string]string
		Expected                   map[string]float64
	}
	raw, err := os.ReadFile("../../testdata/native/shades.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &ref); err != nil {
		t.Fatal(err)
	}
	v := LeagueVersion()
	if ref.Formula != formulaVersion || ref.Client != v.Client || ref.Tree != v.Tree {
		t.Fatal(v)
	}
	w, m := maceBuild(t)
	w.Items = []baseItem{{Name: "Honed Dagger", Slots: []string{"Weapon 1", "Weapon 2"}, Item: clientmeta.Item{ID: "Metadata/Items/Weapons/OneHandWeapons/Daggers/FourDagger3Endgame", Weapon: [4]int{10, 10, 1000, 1500}}}}
	m.Level = 90
	m.Items = []build.Item{{ID: 1, Raw: "Honed Dagger\n+2.5% to Critical Hit Chance"}, {ID: 2, Raw: "Honed Dagger\n+2.4% to Critical Hit Chance"}}
	m.Slots = map[string]int{"Weapon 1": 1, "Weapon 2": 2}
	m.Groups[0].Gems = []build.Gem{{ID: ref.Gem, Level: ref.Level, Enabled: true}}
	w.Gems = []gem{{ID: ref.Gem}}
	for k, x := range ref.Conditions {
		m.Config[k] = build.ConfigValue{Value: x}
	}
	return w, m, ref.Expected
}

func TestBladeHandsAndFinalStrike(t *testing.T) {
	w, m, expected := bladeModel(t)
	r := modelResult(t, w, m)
	// Два удара на первом шаге, один на втором, два завершающих
	// попадания и два от рывка. За четвёртый шаг добавляется ещё два.
	checkValues(t, r, expected)
	if r.Stats["FullDPS"] <= 0 || r.Stats["ShadeDashDPS"] <= 0 {
		t.Fatal(r.Issues)
	}
	delete(m.Slots, "Weapon 2")
	single := modelResult(t, w, m)
	checkValues(t, single, map[string]float64{"Group1HandHits": 5, "ShadeDashes": 1})
	if single.Stats["FullDPS"] >= r.Stats["FullDPS"] {
		t.Fatal("удары второй руки не учтены")
	}
}

func TestBladeCrescendoAndDistance(t *testing.T) {
	w, m, _ := bladeModel(t)
	group := &m.Groups[0]
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "3.5"}
	group.Gems = append(group.Gems, rotationGem("SupportGemCrescendoTwo", 1), rotationGem("SupportGemCloseCombatTwo", 1))
	m.Config["enemyDistance"] = build.ConfigValue{Value: "2"}
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"FinalStrikes": 2, "FinalStrikeRepeats": 1, "ShadeDashes": 3, "Group1Uses": 3, "CloseCombatPct": 18})
	checkValues(t, r, map[string]float64{"RotationManaSpent": 3 * r.Stats["ManaCost"]})
	m.Config["enemyDistance"] = build.ConfigValue{Value: "3.5"}
	far := modelResult(t, w, m)
	checkValues(t, far, map[string]float64{"CloseCombatPct": 0})
	if far.Stats["FullDPS"] >= r.Stats["FullDPS"] {
		t.Fatal("игнорируется расстояние")
	}
}

func TestBladeAmbushLimitAndExpiry(t *testing.T) {
	w, m, _ := bladeModel(t)
	m.Config["rotationSeconds"] = build.ConfigValue{Value: "1"}
	m.Config["initialShades"] = build.ConfigValue{Value: "5"}
	m.Config["inStealth"] = build.ConfigValue{Value: "true"}
	m.Config["initialDarkness"] = build.ConfigValue{Value: "60"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"InitialDarkness": 30, "FinalStrikes": 1, "ShadeDashes": 3})
	m.Config["shadeLifetime"] = build.ConfigValue{Value: "0.5"}
	checkValues(t, modelResult(t, w, m), map[string]float64{"ShadeDashes": 1})
}

func TestWardAndDecoy(t *testing.T) {
	p := defenceSeries{life: 100, ward: 20}
	p.loseLife(119)
	if p.life != 1 || p.ward != 0 {
		t.Fatal(p)
	}
	p.ward = 2
	p.loseLife(3)
	if p.life != 0 {
		t.Fatal(p)
	}
	b := bladeSeries{limit: 3, interval: 1, nextIncoming: 1, capacity: 2, stock: 2, triggerCooldown: 3, lifetime: 6}
	b.incoming(4)
	if b.triggered != 3 || len(b.expiry) != 3 {
		t.Fatal(b)
	}
}

func TestFreeKalguurOnlyWhenChosen(t *testing.T) {
	r := calculation.Result{Stats: map[string]float64{}}
	r.Modifiers.Add("KalguurEfficiency", modifier.Increase, 100, "test")
	g := build.Gem{ID: "Metadata/Items/Gem/SkillGemAscendancyRemnantsOfKalguur", Level: 20, Enabled: true}
	m := build.Model{Groups: []build.Group{{Enabled: true, Gems: []build.Gem{g}}}}
	if chosenKalguur(m, &r) != 0 {
		t.Fatal("не распознано умение кузницы")
	}
	checkValues(t, r, map[string]float64{"WardCostFactor": .5, "WardRemnantOnKillPct": 25})
	m.Groups[0].Gems[0].Enabled = false
	if chosenKalguur(m, &r) != -1 {
		t.Fatal("выключенное умение не должно участвовать")
	}
}

func TestLeechCurveReview(t *testing.T) {
	v := append([]float64(nil), clientmeta.Recovery().EstimatedResistance...)
	if !checkedLeechCurve(v, clientmeta.ClientBuild()) || v[81] != 9316 || checkedLeechCurve(v, "next") {
		t.Fatal("проверьте таблицу сопротивления похищению")
	}
	v[41]++
	if checkedLeechCurve(v, clientmeta.ClientBuild()) {
		t.Fatal("изменение в середине кривой не обнаружено")
	}
}

func TestBladeManaWaitWithLeech(t *testing.T) {
	f := fight{seconds: 4, waitForMana: true}
	f.mana = poolBudget{cap: 100, regen: 5}
	f.mana.effects = []leechEffect{{end: 1, rate: 15}, {end: 2, rate: 5}}
	g := damageGroup{blades: &bladeSeries{period: .25}}
	g.damage.Stats = map[string]float64{"ManaCost": 35}
	if !f.waitMana(&g) || f.now != 3 || f.mana.current != 35 || f.mana.restored != 20 {
		t.Fatal(f.now, f.mana)
	}
}
