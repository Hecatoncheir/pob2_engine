package cli

import (
	"context"
	"github.com/Hecatoncheir/pob2_engine/internal/engine"
)

func openCalculator(ctx context.Context) (*engine.Calculator, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	c, err := engine.New()
	return c, func() {}, err
}
