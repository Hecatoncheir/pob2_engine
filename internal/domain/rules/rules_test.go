package rules

import (
	"strings"
	"testing"
)

func TestBundle(t *testing.T) {
	p, err := Load(embedded)
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.Evaluate("physical_leech", Values{"physical": 1000, "value": 1600})
	if err != nil || v["physical_leech"] != 160 || v["leech_percent"] != 16 {
		t.Fatal(v, err)
	}
	if _, err := p.Evaluate("leech_percent", Values{"bad": 1}); err == nil {
		t.Fatal("неизвестный вход")
	}
}
func TestInvalidRules(t *testing.T) {
	for _, bad := range []string{"unknown", "1 / 0", "value * 0", "value % 100", "value[0]", "system(value)", "leech_percent", "physical_leech", "min(1)", "pow(10,2000)", "sqrt(-1)"} {
		changed := strings.Replace(string(embedded), "formula: value / 100", "formula: "+bad, 1)
		if _, err := Load([]byte(changed)); err == nil {
			t.Errorf("принято %s", bad)
		}
	}
	for _, bad := range []string{"schema: 1", "extra: 1", "---", "x: &anchor [*anchor]"} {
		data := string(embedded) + "\n" + bad
		if _, err := Load([]byte(data)); err == nil {
			t.Error(bad)
		}
	}
}
func TestExpressions(t *testing.T) {
	for _, formula := range []string{"(8 - 3) * 2 / 10", "floor(1.5)", "max(1, min(0, 3))", "ceil(0.1)", "round(0.7)", "abs(-1)", "pow(2, 0)", "1 || (1 / 0)", "!(0 && 1 / 0)"} {
		f, err := symbols{}.compile(formula)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := f(nil); err != nil || got != 1 {
			t.Error(formula, got, err)
		}
	}
}
func TestBindingValidation(t *testing.T) {
	for _, example := range []string{
		"  - {group: property, key: missing, kind: INC, stat: Mana}",
		"  - {group: tree, key: life, kind: INC, stat: Mana}",
		"  - {group: equipment, key: a, kind: OTHER, stat: Life}",
		"  - {group: property, key: '#% abc', kind: BASE, stat: Life, formula: physical_leech}",
	} {
		if _, err := Load([]byte(string(embedded) + example + "\n")); err == nil {
			t.Error(example)
		}
	}
}
