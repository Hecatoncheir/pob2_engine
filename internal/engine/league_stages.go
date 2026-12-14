package engine

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

type StageEstimate struct {
	Level    int                `json:"level"`
	Status   string             `json:"status"`
	Warnings int                `json:"warnings"`
	Stats    map[string]float64 `json:"stats"`
}
type StageComparison struct {
	Before *StageEstimate `json:"before,omitempty"`
	After  StageEstimate  `json:"after"`
}

func (c *Calculator) estimateStage(ctx context.Context, m build.Model) (StageEstimate, error) {
	r, err := c.calculateModel(ctx, m, calculation.Result{Stats: map[string]float64{}})
	if err != nil {
		return StageEstimate{}, err
	}
	result := StageEstimate{Level: m.Level, Status: r.Status, Warnings: len(r.Issues), Stats: map[string]float64{}}
	for _, key := range []string{"Life", "Mana", "Spirit", "EnergyShield", "EffectiveHitPool", "FullDPS", "FireResist", "ColdResist", "LightningResist", "ChaosResist"} {
		if value, ok := r.Stats[key]; ok {
			result.Stats[key] = value
		}
	}
	return result, nil
}

func (m *migration) compareStage(ctx context.Context, c *Calculator, model build.Model) error {
	after, err := c.estimateStage(ctx, model)
	if err != nil {
		return err
	}
	entry := StageComparison{After: after}
	if len(m.old.Stages) > 0 {
		i := len(m.Stages)
		if i >= len(m.old.Stages) || m.old.Stages[i].Level != model.Level {
			return fmt.Errorf("этап не соответствует исходному снимку")
		}
		entry.Before = &m.old.Stages[i]
	}
	m.Stages = append(m.Stages, entry)
	return nil
}
