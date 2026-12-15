package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func TestNativeFile(t *testing.T) {
	t.Setenv("POB2_ENGINE_CALCULATOR", "disabled")
	var out bytes.Buffer
	args := []string{"native", "--file", "../../../testdata/native/warrior.json"}
	if err := Run(context.Background(), args, nil, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var result native.Result
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Hit == nil || math.Abs(result.Hit.DPS-222.75) > 1e-9 || result.Points != 7 || result.Status != "complete" {
		t.Fatal(out.String())
	}
}

func TestNativeStdin(t *testing.T) {
	var out bytes.Buffer
	plan := `{"version":1,"class":"Warrior","targets":[13397]}`
	err := Run(context.Background(), []string{"native", "--search", "brutal"}, io.NopCloser(strings.NewReader(plan)), &out, io.Discard)
	var partial *ResultStatusError
	if !errors.As(err, &partial) || partial.Status != "partial" || !strings.Contains(out.String(), `"name":"Brutal"`) {
		t.Fatal(out.String(), err)
	}
}

func TestNativeRejectsInvalidDocument(t *testing.T) {
	for _, doc := range []string{`{"version":1,"class":"Warrior","areaLevel":0}`, `{"version":1,"class":"Warrior","areaLevel":101}`, `{"version":1,"class":"Warrior","resistances":{"fire":1.5}}`, `{"version":1,"class":"Warrior","dps":1}`, `{"version":1,"class":"Warrior"}{}`} {
		var usage *UsageError
		err := Run(context.Background(), []string{"native"}, io.NopCloser(strings.NewReader(doc)), io.Discard, io.Discard)
		if !errors.As(err, &usage) {
			t.Fatal(err)
		}
	}
}

func TestCalculateJSONUsesNative(t *testing.T) {
	t.Setenv("POB2_ENGINE_CALCULATOR", "disabled")
	var want bytes.Buffer
	file := "../../../testdata/native/warrior.json"
	if err := Run(t.Context(), []string{"native", "--file", file}, nil, &want, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, "-"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		input := io.NopCloser(bytes.NewReader(append([]byte("  \n"), data...)))
		if err := Run(t.Context(), []string{"calculate", "--file", path}, input, &got, io.Discard); err != nil {
			t.Fatal(err)
		}
		if got.String() != want.String() {
			t.Errorf("другой результат расчёта JSON для %s", path)
		}
	}
}

func TestCalculateJSONDoesNotFallBackToXML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.JSON")
	if err := os.WriteFile(path, []byte("<PathOfBuilding/>"), 0600); err != nil {
		t.Fatal(err)
	}
	err := Run(t.Context(), []string{"calculate", "--file", path}, nil, io.Discard, io.Discard)
	var usage *UsageError
	if !errors.As(err, &usage) || !strings.Contains(err.Error(), "план JSON") {
		t.Fatalf("ожидалась ошибка плана JSON, получено %v", err)
	}
}

func TestNativeRequiresExplicitDamageRange(t *testing.T) {
	const prefix = `{"version":1,"class":"Warrior","hit":{"kind":"spell","element":"cold","seconds":1,`
	for _, bounds := range []string{`"min":0`, `"max":0`, `"min":null,"max":0`, `"min":0,"max":0,"unknown":0`} {
		input := io.NopCloser(strings.NewReader(prefix + bounds + "}}"))
		err := Run(t.Context(), []string{"native"}, input, io.Discard, io.Discard)
		var usage *UsageError
		if !errors.As(err, &usage) {
			t.Fatalf("приняты неверные поля %s", bounds)
		}
	}
	var out bytes.Buffer
	input := io.NopCloser(strings.NewReader(prefix + `"min":0,"max":0}}`))
	if err := Run(t.Context(), []string{"native"}, input, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var result native.Result
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Hit == nil || result.Hit.DPS != 0 {
		t.Fatal(err, out.String())
	}
}

func TestCoverageCommand(t *testing.T) {
	var short, full bytes.Buffer
	for _, cmd := range []struct {
		args []string
		out  *bytes.Buffer
	}{
		{[]string{"coverage"}, &short}, {[]string{"league", "coverage"}, &full},
	} {
		if err := Run(t.Context(), cmd.args, nil, cmd.out, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	var report struct{ Tree native.TreeCoverage }
	if err := json.Unmarshal(short.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(short.Bytes(), full.Bytes()) || report.Tree.Main.Total == 0 || report.Tree.Ascendancies.Total == 0 {
		t.Fatal("Отчёты CLI расходятся или пусты")
	}
	var usage *UsageError
	if err := Run(t.Context(), []string{"coverage", "--unknown"}, nil, io.Discard, io.Discard); !errors.As(err, &usage) {
		t.Fatal(err)
	}
}

func TestCoverageBuild(t *testing.T) {
	file := "../../../testdata/native/sessions/unparsed-custom-modifier.xml"
	xml, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var out, stdin bytes.Buffer
	if err = Run(t.Context(), []string{"coverage", "build", "--file", file}, nil, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err = Run(t.Context(), []string{"coverage", "build"}, io.NopCloser(bytes.NewReader(xml)), &stdin, io.Discard); err != nil {
		t.Fatal(err)
	}
	var report struct {
		Schema           int
		ByCode, BySource map[string]int
		Issues           []struct{ Code, Path string }
	}
	if err = json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	// Без каталога в отчёте дополнительно будут сообщения о камнях.
	var custom, unsupported int
	for _, issue := range report.Issues {
		if issue.Code != "unsupported" {
			continue
		}
		unsupported++
		if issue.Path == "config.customMods.1" {
			custom++
		}
	}
	if !bytes.Equal(out.Bytes(), stdin.Bytes()) || report.Schema != 1 || custom != 1 || report.ByCode["unsupported"] != unsupported || report.BySource["config"] == 0 {
		t.Fatal(report)
	}
	if err = Run(t.Context(), []string{"coverage", "build"}, io.NopCloser(strings.NewReader("<")), io.Discard, io.Discard); err == nil {
		t.Fatal("Повреждённый XML принят")
	}
}
