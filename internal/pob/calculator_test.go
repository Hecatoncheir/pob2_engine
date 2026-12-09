package pob

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

func TestMain(m *testing.M) {
	runners := map[string]func([]string) error{
		"_pob-lua":       RunWorker,
		"_workbench-lua": RunWorkbenchWorker,
	}
	if len(os.Args) < 2 || runners[os.Args[1]] == nil {
		os.Exit(m.Run())
	}
	if err := runners[os.Args[1]](os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

var spells = []struct {
	name, file string
	dps        float64
}{
	{"Fireball", "fireball.xml", 8.9166666666667},
	{"Frostbolt", "0.0.2/cases/frostbolt-minimal.xml", 9.1},
	{"Spark", "0.0.2/cases/spark-minimal.xml", 8.5642857142857},
}

func localCalculator(t testing.TB) *Calculator {
	t.Helper()
	if os.Getenv("POB2_ENGINE_POB_DIR") == "" {
		t.Skip("для проверки Lua укажите POB2_ENGINE_POB_DIR")
	}
	manager, err := Local()
	if err != nil {
		t.Fatal(err)
	}
	installation, err := manager.Installed()
	if err != nil {
		t.Fatal(err)
	}
	engine, err := NewCalculator(installation)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Close() })
	return engine
}

func readBuild(t testing.TB, path string) *build.Document {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "reference", path))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := build.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestLuaCalculatesOriginalBuilds(t *testing.T) {
	engine := localCalculator(t)
	for _, spell := range spells {
		t.Run(spell.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			result, err := engine.Calculate(ctx, readBuild(t, spell.file))
			if err != nil {
				t.Fatal(err)
			}
			if result.Skill != spell.name || math.Abs(result.Stats["TotalDPS"]-spell.dps) > 1e-8 ||
				result.Status != "complete" || len(result.Issues) != 0 {
				t.Fatalf("неожиданный расчёт: %s, DPS %.9f, статус %s, предупреждения %v",
					result.Skill, result.Stats["TotalDPS"], result.Status, result.Issues)
			}
		})
	}
}

func TestLuaReportsUnsupportedModifierAfterEdit(t *testing.T) {
	engine := localCalculator(t)
	data, err := gamedata.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	const unsupported = "Unknown custom modifier for this fixture"
	value := &build.ConfigValue{Type: "string", Value: "100% increased Spell Damage\n" + unsupported}
	doc, err := readBuild(t, spells[0].file).Edited(build.Edit{Config: &build.ConfigEdit{Name: "customMods", Value: value}}, data)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	result, err := engine.Calculate(ctx, doc)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(result.Stats["TotalDPS"]-2*spells[0].dps) > 1e-8 || result.Status != "partial" {
		t.Fatalf("неожиданный расчёт после правки: %.9f, %s", result.Stats["TotalDPS"], result.Status)
	}
	for _, issue := range result.Issues {
		if issue.Code == "unsupported_modifier" && issue.Message == unsupported {
			return
		}
	}
	t.Fatalf("не получено предупреждение о модификаторе: %v", result.Issues)
}

func TestLuaEditsDefaultCustomModifierBlock(t *testing.T) {
	engine := localCalculator(t)
	if engine.installation.Version != "v0.24.0" {
		t.Skip("формат блоков появился в PoB v0.24.0")
	}
	const blocks = `<CustomModifierBlock title="Default" enabled="true">10% increased Spell Damage</CustomModifierBlock>` +
		`<CustomModifierBlock title="Дополнительный" enabled="true">25% increased Spell Damage</CustomModifierBlock>` +
		`<CustomModifierBlock title="Выключенный" enabled="false">900% increased Spell Damage</CustomModifierBlock>`
	input, err := readBuild(t, spells[0].file).ExportWithoutProgression()
	if err != nil {
		t.Fatal(err)
	}
	xml := bytes.Replace(input, []byte("</ConfigSet>"), []byte(blocks+"</ConfigSet>"), 1)
	doc, err := build.Parse(xml)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	assertCustomModifierDPS(t, ctx, engine, doc, 1.35)
	value := &build.ConfigValue{Type: "string", Value: "100% increased Spell Damage"}
	doc = editCustomModifier(t, doc, value)
	assertCustomModifierDPS(t, ctx, engine, doc, 2.25)
	doc = editCustomModifier(t, doc, nil)
	assertCustomModifierDPS(t, ctx, engine, doc, 1.25)
}

func editCustomModifier(t *testing.T, doc *build.Document, value *build.ConfigValue) *build.Document {
	t.Helper()
	data, err := gamedata.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	edited, err := doc.Edited(build.Edit{Config: &build.ConfigEdit{Name: "customMods", Value: value}}, data)
	if err != nil {
		t.Fatal(err)
	}
	return edited
}

func assertCustomModifierDPS(t *testing.T, ctx context.Context, engine *Calculator, doc *build.Document, multiplier float64) {
	t.Helper()
	result, err := engine.Calculate(ctx, doc)
	if err != nil || result.Status != "complete" || math.Abs(result.Stats["TotalDPS"]-spells[0].dps*multiplier) > 1e-8 {
		t.Fatalf("множитель %.2f: DPS %.9f, статус %s, ошибка %v", multiplier, result.Stats["TotalDPS"], result.Status, err)
	}
}

func BenchmarkCalculators(b *testing.B) {
	lua := localCalculator(b)
	for _, spell := range spells {
		doc := readBuild(b, spell.file)
		b.Run(spell.name+"/Lua", func(b *testing.B) { benchmarkCalculation(b, lua, doc) })
	}
}

func benchmarkCalculation(b *testing.B, engine calculation.Calculator, doc *build.Document) {
	ctx, cancel := context.WithTimeout(b.Context(), 40*time.Second)
	defer cancel()
	if _, err := engine.Calculate(ctx, doc); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := engine.Calculate(ctx, doc); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompareSupports(b *testing.B) {
	engine := localCalculator(b)
	doc := readBuild(b, "witch-flame-wall-fireball.xml")
	const gems = "Metadata/Items/Gems/"
	ids := []string{
		gems + "SkillGemControlledDestructionSupport", gems + "SkillGemRapidCastingSupport",
		gems + "SkillGemElementalFocusSupport", gems + "SkillGemPierceSupport",
		gems + "SkillGemFirePenetrationSupport", gems + "SkillGemMagnifiedAreaSupport",
		gems + "SkillGemConcentratedAreaSupport", gems + "SkillGemConsideredCastingSupport",
	}
	for _, count := range []int{1, 8} {
		b.Run(fmt.Sprintf("%d", count), func(b *testing.B) {
			draft := build.SupportDraft{
				Gems:        []build.SkillGroupGem{{ID: gems + "SkillGemFireball", Level: 4}},
				TargetIndex: 1,
				SupportIDs:  ids[:count],
			}
			benchmarkCompareSupports(b, engine, doc, draft)
		})
	}
}

func benchmarkCompareSupports(b *testing.B, engine *Calculator, doc *build.Document, draft build.SupportDraft) {
	ctx, cancel := context.WithTimeout(b.Context(), 90*time.Second)
	defer cancel()
	result, err := engine.CompareSupports(ctx, doc, draft)
	if err != nil || result.Before == nil || len(result.Results) != len(draft.SupportIDs) {
		b.Fatalf("неверный результат сравнения: %+v, %v", result, err)
	}
	for _, row := range result.Results {
		if row.After == nil || row.Error != nil {
			b.Fatalf("не рассчитана поддержка: %+v", row)
		}
	}
	for b.Loop() {
		if _, err := engine.CompareSupports(ctx, doc, draft); err != nil {
			b.Fatal(err)
		}
	}
}
