package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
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
	for _, doc := range []string{`{"version":1,"class":"Warrior","dps":1}`, `{"version":1,"class":"Warrior"}{}`} {
		var usage *UsageError
		err := Run(context.Background(), []string{"native"}, io.NopCloser(strings.NewReader(doc)), io.Discard, io.Discard)
		if !errors.As(err, &usage) {
			t.Fatal(err)
		}
	}
}
