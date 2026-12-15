package engine

import (
	"context"
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// AuditInput не содержит путей. Даже через MCP сверка не открывает чужие файлы.
type AuditInput struct {
	XML      string             `json:"xml"`
	Expected map[string]float64 `json:"expected,omitempty"`
	Absolute float64            `json:"absolute,omitempty"`
	Relative float64            `json:"relative,omitempty"`
}

type Difference struct {
	Expected float64  `json:"expected"`
	Actual   *float64 `json:"actual,omitempty"`
	Delta    float64  `json:"delta,omitempty"`
	Reason   string   `json:"reason"`
}

type AuditReport struct {
	Input       string                `json:"input"`
	Client      string                `json:"client"`
	Package     string                `json:"package"`
	Status      string                `json:"status"`
	Class       string                `json:"class"`
	Ascendancy  string                `json:"ascendancy"`
	Level       int                   `json:"level"`
	WeaponSet   int                   `json:"weaponSet"`
	Nodes       int                   `json:"nodes"`
	Items       int                   `json:"items"`
	Groups      int                   `json:"groups"`
	Stats       map[string]float64    `json:"stats"`
	Issues      []build.Issue         `json:"issues,omitempty"`
	Matched     int                   `json:"matched"`
	Differences map[string]Difference `json:"differences"`
}

func Audit(ctx context.Context, in AuditInput) (AuditReport, error) {
	var result AuditReport
	if in.Absolute < 0 || in.Relative < 0 || in.Relative > 1 || len(in.Expected) > 2048 {
		return result, fmt.Errorf("ожидается не более 2048 значений, неотрицательный допуск и относительная погрешность от 0 до 1")
	}
	doc, err := build.Parse([]byte(in.XML))
	if err != nil {
		return result, err
	}
	c, err := New()
	if err != nil {
		return result, err
	}
	r, err := c.Calculate(ctx, doc)
	if err != nil {
		return result, err
	}
	m, _ := doc.Model()
	result = auditResult(m, r)
	result.compare(in)
	return result, nil
}

func auditResult(m build.Model, r calculation.Result) AuditReport {
	return AuditReport{Input: r.InputSHA256, Client: clientmeta.ClientBuild(), Package: rules.Active().Status().SHA256,
		Class: m.Class, Ascendancy: m.Ascendancy, Level: m.Level, WeaponSet: m.WeaponSet, Nodes: len(m.Nodes),
		Items: len(m.Items), Groups: len(m.Groups), Stats: r.Stats, Issues: r.Issues}
}

func (r *AuditReport) compare(in AuditInput) {
	r.Status = "uncompared"
	r.Matched = 0
	r.Differences = map[string]Difference{}
	for stat, want := range in.Expected {
		got, ok := r.Stats[stat]
		delta := got - want
		switch {
		case !ok:
			r.Differences[stat] = Difference{Expected: want, Reason: "missing"}
		case math.Abs(delta) > math.Max(in.Absolute, math.Abs(want)*in.Relative):
			r.Differences[stat] = Difference{Expected: want, Actual: &got, Delta: delta, Reason: "outside_tolerance"}
		default:
			r.Matched++
		}
	}
	if r.Matched > 0 {
		r.Status = "match"
	}
	if len(r.Differences) > 0 {
		r.Status = "different"
	}
}
