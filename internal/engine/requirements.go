package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

func (c *Calculator) checkSlot(ctx context.Context, m build.Model, slot string, e equipment) error {
	if e.name == "" || !slices.Contains(e.allowed, slot) {
		return fmt.Errorf("проверьте название, базу и слот предмета %s", slot)
	}
	if e.definition.Requires == [3]int{} && e.level == 0 {
		return ctx.Err()
	}
	if m.Level < e.level {
		return fmt.Errorf("требуется уровень %d, сейчас %d", e.level, m.Level)
	}
	return c.checkAttributes(ctx, m, slot, e.definition.Requires)
}

func (c *Calculator) checkAttributes(ctx context.Context, m build.Model, slot string, required [3]int) error {
	m.Slots = maps.Clone(m.Slots)
	delete(m.Slots, slot)
	for set := 1; set <= 2; set++ {
		if !slotVisible(slot, set) {
			continue
		}
		m.WeaponSet = set
		r, err := c.calculateModel(ctx, m, calculation.Result{Stats: map[string]float64{}})
		if err != nil {
			return err
		}
		if err := requirements(r.Stats, required, set); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func requirements(stats map[string]float64, required [3]int, set int) error {
	names := []string{"силы", "ловкости", "интеллекта"}
	for i, key := range []string{"Str", "Dex", "Int"} {
		if stats[key] < float64(required[i]) {
			return fmt.Errorf("набор %d требует %d %s, доступно %g", set, required[i], names[i], stats[key])
		}
	}
	return nil
}

func (c *Calculator) checkPreview(ctx context.Context, d *build.Document, slot string, e *equipment) bool {
	if slot == "" {
		return true
	}
	m, err := d.Model()
	if err == nil {
		err = c.checkSlot(ctx, m, slot, *e)
	}
	if err == nil {
		return true
	}
	e.lines = append(e.lines, row{"text": strings.TrimSpace(err.Error()), "size": 14})
	return false
}
