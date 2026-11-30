package pob

import (
	"context"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func (c *Calculator) NormalizeProgression(ctx context.Context, candidate *build.Document) (*build.Document, error) {
	xml, err := candidate.ExportWithoutProgression()
	if err != nil {
		return nil, err
	}
	normalized, err := c.generateXML(ctx, "loadBuild", map[string]any{"xml": pobXML.Replace(string(xml))})
	if err != nil {
		return nil, err
	}
	return build.Parse([]byte(normalized))
}
