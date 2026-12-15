package cli

import (
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const coverageHelp = `coverage
coverage list [--group main|ascendancies|classes|branches] [--mode default|traps|daggers]
              [--kind missing|partial|unknown|conditional|recognized|all]
              [--query ТЕКСТ] [--offset N] [--limit N]
Без параметров list показывает первые 25 узлов с пропусками.
`

func (r runner) coverage(args []string) error {
	if len(args) == 0 {
		return r.leagueInfo([]string{"coverage"})
	}
	if args[0] == "--help" || len(args) == 2 && args[0] == "list" && args[1] == "--help" {
		_, err := fmt.Fprint(r.out, coverageHelp)
		return err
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
