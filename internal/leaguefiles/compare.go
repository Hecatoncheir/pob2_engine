package leaguefiles

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/engine"
)

const (
	Current  = "current"
	Previous = "1.0.0"
)

type Reader func(string) (engine.Baseline, error)

// Load не запускает код из архива и не подменяет установленную версию.
func (read Reader) Load(name string) (engine.Baseline, error) {
	switch name {
	case "":
		return engine.Baseline{}, fmt.Errorf("укажите исходный снимок")
	case Previous:
		return engine.PreviousTree()
	case Current:
		return engine.Baseline{}, fmt.Errorf("для сравнения от текущего выпуска укажите целевой снимок")
	default:
		return read(name)
	}
}

func (read Reader) catalog(ctx context.Context, name, other string) (league.Catalog, error) {
	if err := ctx.Err(); err != nil {
		return league.Catalog{}, err
	}
	if name != Current {
		b, err := read.Load(name)
		return b.Catalog, err
	}
	if other == Previous {
		tree, err := native.LeagueTree(false)
		tree.Version = engine.LeagueVersion()
		return tree, err
	}
	c, err := engine.New()
	if err != nil {
		return league.Catalog{}, err
	}
	return c.LeagueCatalog()
}

func (read Reader) Compare(ctx context.Context, from, to string, query league.Query) (engine.LeagueReport, error) {
	if from == "" && to == "" {
		return engine.LeagueReport{}, fmt.Errorf("укажите хотя бы один снимок для сравнения")
	}
	if from == "" {
		from = Current
	}
	if to == "" {
		to = Current
	}
	a, err := read.catalog(ctx, from, to)
	if err != nil {
		return engine.LeagueReport{}, err
	}
	b, err := read.catalog(ctx, to, from)
	if err != nil {
		return engine.LeagueReport{}, err
	}
	return engine.CompareCatalogs(a, b).Select(query)
}
