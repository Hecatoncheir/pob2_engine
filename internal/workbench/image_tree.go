package workbench

import (
	"context"
	"fmt"
	"image"
	"math"
)

func paintTree(ctx context.Context, canvas *workbenchCanvas, options imageOptions, data imageData) (map[string]any, error) {
	if len(data.Tree.Nodes) == 0 {
		return nil, fmt.Errorf("в дереве нет узлов")
	}
	extent := 1.0
	for _, n := range data.Tree.Nodes {
		extent = max(extent, math.Abs(n.X), math.Abs(n.Y))
	}
	scale := float64(min(options.width-80, options.height-200)) / (2 * extent)
	points := map[int]image.Point{}
	for _, n := range data.Tree.Nodes {
		points[n.ID] = image.Pt(options.width/2+int(scale*n.X), options.height/2+32+int(scale*n.Y))
	}
	for _, edge := range data.Tree.Edges {
		a, b := points[edge.FromNode], points[edge.ToNode]
		count := max(1, int(math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))))
		for i := range count {
			p := a.Add(b.Sub(a).Mul(i).Div(count))
			canvas.pixels.Set(p.X, p.Y, imagePanel)
		}
	}
	allocated := 0
	for _, n := range data.Tree.Nodes {
		p := points[n.ID]
		size, fill := 1, imageMuted
		if n.Allocated {
			allocated++
			size, fill = 4, imageGold
			if options.labels {
				canvas.text(p.X+6, p.Y, n.Name, 12, imageText)
			}
		}
		canvas.box(image.Rect(p.X-size, p.Y-size, p.X+size, p.Y+size), fill)
	}
	return map[string]any{"nodeCount": len(points), "allocatedNodeCount": allocated, "source": "ggg-native"}, ctx.Err()
}
