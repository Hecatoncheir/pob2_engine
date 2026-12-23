package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/engine"
	"github.com/Hecatoncheir/pob2_engine/internal/leaguefiles"
)

const leagueHelp = `league version
league coverage  (распознавание дерева и параметры каталога)
league character --file ПЕРСОНАЖ.json  (или - для stdin, возвращает XML копии и предупреждения)
league character --with-plan --file -  (JSON с полями build — XML и data — ответ GGG)
league list
league snapshot --out СНИМОК.json [--file СБОРКА.xml]
league compare [--from ИСТОЧНИК] [--to ЦЕЛЬ] [--summary] [--category РАЗДЕЛ] [--kind added|removed|changed] [--query ТЕКСТ] [--offset N --limit N]
league compare --from ИСТОЧНИК [--file СБОРКА.xml] [--out КОПИЯ.xml --expect ХЕШ]

Источники и цели — current, 1.0.0, путь к JSON или @имя.json в папке снимков.
Если указан один снимок, другая сторона — current. При явном --to сравниваются только данные.
Для сохранения в папке снимков используйте league snapshot --out @имя.json.`

type leagueArgs struct {
	file, from, to, out, expect string
	query                       league.Query
}

func (r runner) league(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "--help" {
		_, err := fmt.Fprintln(r.out, leagueHelp)
		return err
	}
	switch args[0] {
	case "character":
		return r.characterPreview(ctx, args[1:])
	case "version", "list", "coverage":
		return r.leagueInfo(args)
	case "compare", "snapshot":
	default:
		return &UsageError{Err: fmt.Errorf("см. league --help")}
	}
	var a leagueArgs
	if err := r.parseLeague(args, &a); err != nil {
		return err
	}
	if args[0] == "snapshot" {
		return r.snapshotLeague(ctx, a)
	}
	return r.compareLeague(ctx, a)
}

func (r runner) leagueXML(ctx context.Context, path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}
	xml, err := r.readInput(ctx, path)
	if err == nil && len(xml) == 0 {
		return nil, fmt.Errorf("пустая сборка XML")
	}
	return xml, err
}

func (r runner) snapshotLeague(ctx context.Context, a leagueArgs) error {
	if a.out == "" {
		return fmt.Errorf("укажите --out для снимка лиги")
	}
	xml, err := r.leagueXML(ctx, a.file)
	if err != nil {
		return err
	}
	var version league.Version
	if name, ok := strings.CutPrefix(a.out, "@"); ok {
		version, err = leaguefiles.ProfileArchive("").Save(ctx, name, xml)
	} else {
		version, err = leaguefiles.SavePath(ctx, a.out, xml)
	}
	if err != nil {
		return err
	}
	return r.write(version)
}

func (r runner) compareLeague(ctx context.Context, a leagueArgs) error {
	if a.to != "" {
		if a.out != "" || a.expect != "" || a.file != "" {
			return fmt.Errorf("с --to сравниваются только каталоги. Для переноса XML используйте --from без --to")
		}
		return r.compareCatalogs(ctx, a)
	}
	if a.from == leaguefiles.Previous && a.file == "" && a.out == "" && a.expect == "" {
		return r.compareCatalogs(ctx, a)
	}
	if (a.out == "") != (a.expect == "") {
		return fmt.Errorf("для переноса укажите --out и --expect вместе")
	}
	old, err := leaguefiles.Reader(leaguefiles.ReadPath).Load(a.from)
	if err != nil {
		return err
	}
	xml, err := r.leagueXML(ctx, a.file)
	if err != nil {
		return err
	}
	return r.reviewBuild(ctx, old, xml, a)
}

func (r runner) compareCatalogs(ctx context.Context, a leagueArgs) error {
	report, err := leaguefiles.Reader(leaguefiles.ReadPath).Compare(ctx, a.from, a.to, a.query)
	if err != nil {
		return err
	}
	return r.write(report)
}

func (r runner) reviewBuild(ctx context.Context, old engine.Baseline, xml []byte, a leagueArgs) error {
	c, err := engine.New()
	if err != nil {
		return err
	}
	report, err := c.CompareLeague(ctx, old, xml)
	if err != nil {
		return err
	}
	report, err = report.Select(a.query)
	if err != nil {
		return err
	}
	if a.out != "" {
		if report.Preview == "" || a.expect != report.Preview {
			return fmt.Errorf("копия недоступна или проверка устарела. Повторите сравнение")
		}
		if err = leaguefiles.WritePath(a.out, report.Copy); err != nil {
			return err
		}
	}
	return r.write(report)
}

func (r runner) parseLeague(args []string, a *leagueArgs) error {
	fs := r.flags("league " + args[0])
	fs.StringVar(&a.file, "file", "", "сборка XML")
	fs.StringVar(&a.out, "out", "", "новый файл без замены существующего")
	if args[0] == "compare" {
		fs.StringVar(&a.from, "from", "", "исходный снимок")
		fs.StringVar(&a.to, "to", "", "целевой снимок для сравнения данных")
		fs.StringVar(&a.expect, "expect", "", "хеш предварительного просмотра копии")
		fs.StringVar(&a.query.Category, "category", "", "nodes, classes, ascendancies, overrides, gems, items или rules")
		fs.StringVar(&a.query.Kind, "kind", "", "added, removed или changed")
		fs.StringVar(&a.query.Text, "query", "", "искать в ID, названии и свойствах")
		fs.BoolVar(&a.query.Summary, "summary", false, "только счётчики")
		fs.IntVar(&a.query.Limit, "limit", 0, "размер страницы до 100, по умолчанию весь отчёт")
		fs.IntVar(&a.query.Offset, "offset", 0, "пропустить совпадения")
	}
	return parse(fs, args[1:])
}

func (r runner) leagueInfo(args []string) error {
	if len(args) != 1 {
		return &UsageError{Err: fmt.Errorf("league %s не принимает аргументы", args[0])}
	}
	if args[0] == "version" {
		return r.write(engine.LeagueVersion())
	}
	if args[0] == "coverage" {
		report, err := engine.CatalogReport()
		if err != nil {
			return err
		}
		return r.write(report)
	}
	list, err := leaguefiles.ProfileArchive("").List()
	if err != nil {
		return err
	}
	return r.write(list)
}

func (r runner) characterPreview(ctx context.Context, args []string) error {
	withPlan := len(args) > 0 && args[0] == "--with-plan"
	if withPlan {
		args = args[1:]
	}
	if len(args) != 2 || args[0] != "--file" {
		return &UsageError{Err: fmt.Errorf("используйте league character --file ПЕРСОНАЖ.json или - для stdin")}
	}
	raw, err := r.readInput(ctx, args[1])
	if err != nil {
		return err
	}
	c, err := engine.New()
	if err != nil {
		return err
	}
	var preview engine.CharacterPreview
	if withPlan {
		preview, err = c.RefreshCharacter(ctx, raw)
	} else {
		preview, err = c.PreviewCharacter(ctx, raw)
	}
	if err != nil {
		return err
	}
	return r.write(preview)
}
