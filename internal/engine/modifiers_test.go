package engine

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const frostboltID = "Metadata/Items/Gems/SkillGemFrostbolt"
const rapidID = "Metadata/Items/Gems/SupportGemArcaneTempo"

// Минимальная выборка из client-data.json снимка 27353744.
// Полный пакет для запуска теста в репозитории движка не требуется.
func modifierBuild(t *testing.T) *Workbench {
	t.Helper()
	w := newSession(t)
	w.Items = []baseItem{{Name: "Brimmed Helm", Slots: []string{"Helmet"}, Defence: [3]float64{26, 20, 0}}}
	w.Gems = []gem{{ID: frostboltID, Damage: map[int][]any{10: {"cold", 38.0, 56.0}}}}
	data, err := os.ReadFile("../../testdata/native/modifiers.xml")
	if err != nil {
		t.Fatal(err)
	}
	w.doc, err = build.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func checkValues(t *testing.T, r calculation.Result, want map[string]float64) {
	t.Helper()
	for stat, value := range want {
		if got, ok := r.Stats[stat]; !ok || math.IsNaN(got) || math.Abs(got-value) > 1e-9 {
			t.Errorf("%s = %g, ожидалось %g", stat, got, value)
		}
	}
}

func hasSource(r calculation.Result, source string) bool {
	return slices.ContainsFunc(r.Modifiers, func(m modifier.Modifier) bool { return m.Source == source })
}

func checkWarning(t *testing.T, r calculation.Result, path string) {
	t.Helper()
	if !slices.ContainsFunc(r.Issues, func(i build.Issue) bool { return i.Path == path && i.Message != "" }) || hasSource(r, path) {
		t.Errorf("ожидалось предупреждение без модификатора для %s, получены %v", path, r.Issues)
	}
}

func TestModifierReport(t *testing.T) {
	w := modifierBuild(t)
	r, err := w.Calculate(t.Context(), w.doc)
	if err != nil {
		t.Fatal(err)
	}
	checkValues(t, r, map[string]float64{"Armour": 121, "Evasion": 27, "Int": 7, "tree.melee": 20, "Speed": 1.15, "HitDPS": 88.228})
	zero := modifier.Modifier{Stat: "Int", Kind: modifier.Base, Source: "item.3.Helmet.line.3", Value: 0}
	if !slices.Contains(r.Modifiers, zero) || hasSource(r, "tree.38646") || hasSource(r, "item.2.Weapon 1 Swap.line.2") {
		t.Fatal(r.Modifiers)
	}
	if hasSource(r, "item.3.Helmet.line.4") {
		t.Fatal("локальный процент брони применён дважды")
	}
	checkWarning(t, r, "config.customMods.5")
	raw, err := w.ReadBuildReport(t.Context(), w.doc, "")
	if err != nil {
		t.Fatal(err)
	}
	var report calculation.Result
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(report.Modifiers, r.Modifiers) || !slices.Equal(report.Issues, r.Issues) {
		t.Fatal("в отчёте изменились источники или предупреждения")
	}
}

func modelResult(t *testing.T, w *Workbench, m build.Model) calculation.Result {
	t.Helper()
	r, err := w.calculateModel(t.Context(), m, calculation.Result{Stats: map[string]float64{}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestActiveModifiers(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	m.WeaponSet = 2
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"Armour": 145, "tree.melee": 10, "HitDPS": 101.752})
	if hasSource(r, "tree.46325") || hasSource(r, "item.1.Weapon 1.line.2") {
		t.Fatal("сохранились бонусы первого набора", r.Modifiers)
	}
	m.Groups[0].Gems[1].Enabled = false
	m.Config["projectileSpell"] = build.ConfigValue{Value: "false"}
	m.Groups = append(m.Groups, build.Group{Enabled: true, Gems: []build.Gem{{ID: frostboltID, Enabled: true}, {ID: rapidID, Enabled: true}}})
	r = modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"HitDPS": 85.68, "Speed": 1})
	if hasSource(r, "gem.1.2."+rapidID) || hasSource(r, "gem.2.2."+rapidID) {
		t.Fatal("учтена отключённая поддержка или другая группа")
	}
}

func TestUnknownModifiers(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	m.Groups[0].Gems = append(m.Groups[0].Gems, build.Gem{ID: "unknown", Enabled: true}, build.Gem{ID: rapidID, Enabled: true})
	m.Groups[0].Gems[0].Quality = 20
	r := modelResult(t, w, m)
	checkValues(t, r, map[string]float64{"QualityPierced": 20})
	checkWarning(t, r, "gem.1.3.unknown")
	checkWarning(t, r, "gem.1.4."+rapidID)
	checkValues(t, r, map[string]float64{"HitDPS": 88.228})
	m.Config["increasedDamage"] = build.ConfigValue{Value: "NaN"}
	r = modelResult(t, w, m)
	checkWarning(t, r, "config.increasedDamage")
	if _, ok := r.Stats["HitDPS"]; ok {
		t.Fatal("неверный параметр подменён нулём")
	}
}

func TestPropertyLines(t *testing.T) {
	for _, line := range []string{"100% increased Damage while Moving", "50% increased Armour", "10% increased Attack Speed", "100% increased Physical Damage", "101% less Spell Damage"} {
		if mods := parseProperty(strings.ToLower(line), "item", false); len(mods) > 0 {
			t.Errorf("%s — %v", line, mods)
		}
	}
	var mods modifier.List
	for _, line := range []string{"+4 ко всем характеристикам", "-2 to Strength", "12,5% повышение скорости сотворения чар", "2.5% reduced cast speed", "10% больше урона от чар"} {
		mods = append(mods, parseProperty(strings.ToLower(line), "config", true)...)
	}
	scope := modifier.Scope{"spell": true}
	if mods.Resolve("Str", nil).Base != 2 || mods.Resolve("Dex", nil).Base != 4 || mods.Resolve("Int", nil).Base != 4 || mods.Resolve("Speed", scope).Increased != 10 || mods.Resolve("Damage", scope).MoreFactor != 1.1 {
		t.Fatal(mods)
	}
}

func TestUnknownConditionAndMissingTime(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	delete(m.Config, "castSeconds")
	m.Config["unknown"] = build.ConfigValue{Value: "0"}
	r := modelResult(t, w, m)
	checkWarning(t, r, "config.unknown")
	if _, ok := r.Stats["HitDPS"]; !ok || hasSource(r, "config.castSeconds") || r.Stats["CastSeconds"] != 0.8 {
		t.Fatal("ожидалось базовое время из клиента")
	}
	checkValues(t, r, map[string]float64{"base.cold.min": 38, "base.cold.max": 56})
}

func TestDefenceHeaderOverridesBaseOnce(t *testing.T) {
	w := modifierBuild(t)
	e := w.parseItem("Brimmed Helm\nArmour: 0\nArmour: 90\n+4 to Strength\n+4 to Strength")
	armour := e.mods.Resolve("Armour", nil)
	if !armour.Known || armour.Base != 0 || e.mods.Resolve("Str", nil).Base != 8 {
		t.Fatal(e.mods)
	}
	if len(e.unknown) != 1 || e.unknown[0].Source != "line.3" {
		t.Fatal("пропущен повтор заголовка", e.unknown)
	}
}

func TestSupportedZeroPreview(t *testing.T) {
	w := modifierBuild(t)
	m, err := w.doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	m.Groups[0].Gems = m.Groups[0].Gems[:1]
	w.rules["zero"] = clientmeta.Support{Effects: map[string]float64{"cast": 0}, Costs: map[int]int{1: 100}}
	before, err := w.hitDPS(t.Context(), m, compareArmourRotation(m))
	if err != nil || before == nil {
		t.Fatal(err)
	}
	preview, err := w.variant(t.Context(), m, before, "zero", compareArmourRotation(m))
	if err != nil || preview.Error != nil || preview.Delta == nil || *preview.Delta != 0 {
		t.Fatalf("потерян известный нулевой эффект: %+v, %v", preview, err)
	}
}
