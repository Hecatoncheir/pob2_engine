package cli

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/engine"
)

const coverageHelp = `coverage
coverage build --file СБОРКА.xml   (или --file - для stdin)
coverage list [--group main|ascendancies|classes|branches] [--mode default|traps|daggers]
              [--kind missing|partial|unknown|conditional|recognized|all]
              [--query ТЕКСТ] [--offset N] [--limit N]
Без параметров list показывает первые 25 узлов с пропусками.
`

func (r runner) coverage(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return r.leagueInfo([]string{"coverage"})
	}
	if args[0] == "--help" || len(args) == 2 && (args[0] == "list" || args[0] == "build") && args[1] == "--help" {
		_, err := fmt.Fprint(r.out, coverageHelp)
		return err
	}
	if args[0] == "build" {
		return r.coverageBuild(ctx, args[1:])
	}
	if args[0] != "list" {
		return &UsageError{Err: fmt.Errorf("неизвестное действие coverage %q", args[0])}
	}
	fs := r.flags("coverage list")
	var q native.CoverageQuery
	fs.StringVar(&q.Group, "group", "", "группа дерева")
	fs.StringVar(&q.Kind, "kind", "", "вид разбора")
	fs.StringVar(&q.Query, "query", "", "строка поиска")
	fs.StringVar(&q.Mode, "mode", "", "режим")
	fs.IntVar(&q.Offset, "offset", 0, "смещение")
	fs.IntVar(&q.Limit, "limit", 25, "размер страницы")
	if err := parse(fs, args[1:]); err != nil {
		return err
	}
	page, err := native.ListCoverage(q)
	if err != nil {
		return &UsageError{Err: err}
	}
	return r.write(page)
}

func (r runner) coverageBuild(ctx context.Context, args []string) error {
	fs := r.flags("coverage build")
	path := fs.String("file", "-", "XML сборки")
	if err := parse(fs, args); err != nil {
		return err
	}
	raw, err := r.readInput(ctx, *path)
	if err != nil {
		return err
	}
	result, err := engine.CheckCoverage(ctx, engine.CoverageBuildInput{XML: string(raw)})
	if err != nil {
		return err
	}
	return r.write(result)
}
