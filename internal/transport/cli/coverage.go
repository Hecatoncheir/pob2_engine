package cli

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/engine"
)

const coverageHelp = `coverage
coverage diff --from ДО.json --to ПОСЛЕ.json
coverage build --file СБОРКА.xml   (или --file - для stdin)
coverage list [--group main|ascendancies|classes|branches] [--mode default|traps|daggers]
              [--kind missing|partial|unknown|pending|bonus|scenario|conditional|recognized|all]
              [--query ТЕКСТ] [--offset N] [--limit N]
Без параметров list показывает первые 25 узлов с пропусками.
`

func (r runner) coverage(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return r.leagueInfo([]string{"coverage"})
	}
	if args[0] == "--help" || len(args) == 2 && args[1] == "--help" {
		_, err := fmt.Fprint(r.out, coverageHelp)
		return err
	}
	switch args[0] {
	case "build":
		return r.coverageBuild(ctx, args[1:])
	case "diff":
		return r.coverageDiff(ctx, args[1:])
	case "list":
		return r.coverageList(args[1:])
	default:
		return &UsageError{Err: fmt.Errorf("неизвестное действие coverage %q", args[0])}
	}
}

func (r runner) coverageList(args []string) error {
	fs := r.flags("coverage list")
	var q native.CoverageQuery
	fs.StringVar(&q.Group, "group", "", "группа дерева")
	fs.StringVar(&q.Kind, "kind", "", "вид разбора")
	fs.StringVar(&q.Query, "query", "", "строка поиска")
	fs.StringVar(&q.Mode, "mode", "", "режим")
	fs.IntVar(&q.Offset, "offset", 0, "смещение")
	fs.IntVar(&q.Limit, "limit", 25, "размер страницы")
	if err := parse(fs, args); err != nil {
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

func (r runner) coverageDiff(ctx context.Context, args []string) error {
	fs := r.flags("coverage diff")
	from := fs.String("from", "", "первый отчёт coverage build")
	to := fs.String("to", "", "второй отчёт coverage build")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *from == "" || *to == "" || *from == "-" && *to == "-" {
		return &UsageError{Err: fmt.Errorf("укажите --from и --to, только один отчёт можно читать из stdin")}
	}
	var pair engine.CoveragePair
	for _, part := range []struct {
		path string
		out  *engine.BuildCoverage
	}{{*from, &pair.From}, {*to, &pair.To}} {
		raw, err := r.readInput(ctx, part.path)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, part.out); err != nil {
			return fmt.Errorf("отчёт %s: %w", part.path, err)
		}
	}
	result, err := engine.CompareCoverage(pair)
	if err != nil {
		return err
	}
	return r.write(result)
}
