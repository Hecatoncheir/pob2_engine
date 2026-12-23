package mcpapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/engine"
	"github.com/Hecatoncheir/pob2_engine/internal/leaguefiles"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	leagueReview   = "pob_league_review"
	coverageDiff   = "pob_coverage_diff"
	coverageBuild  = "pob_coverage_build"
	coverageList   = "pob_coverage_list"
	leagueCoverage = "pob_league_coverage"
	leagueVersion  = "pob_league_version"
	leagueList     = "pob_league_list"
	leagueSnapshot = "pob_league_snapshot"
	leagueCompare  = "pob_league_compare"
)

func leagueTool(name string) bool {
	if _, ok := ruleTools[strings.TrimPrefix(name, "pob_rules_")]; strings.HasPrefix(name, "pob_rules_") && ok {
		return true
	}
	switch name {
	case "pob_audit", coverageDiff, coverageBuild, coverageList, leagueReview, leagueCoverage, leagueVersion, leagueList, leagueSnapshot, leagueCompare:
		return true
	}
	return false
}

type leagueReviewInput struct {
	From string `json:"from" jsonschema:"Имя снимка лиги из pob_league_list либо 1.0.0"`
	XML  string `json:"xml" jsonschema:"XML сборки с необязательным встроенным планом прокачки"`
}

func reviewLeague(ctx context.Context, archive leaguefiles.Archive, in leagueReviewInput) (engine.LeagueReport, error) {
	if len(in.XML) == 0 {
		return engine.LeagueReport{}, fmt.Errorf("укажите XML сборки")
	}
	old, err := leaguefiles.Reader(archive.Read).Load(in.From)
	if err != nil {
		return engine.LeagueReport{}, err
	}
	c, err := engine.New()
	if err != nil {
		return engine.LeagueReport{}, err
	}
	report, err := c.CompareLeague(ctx, old, []byte(in.XML))
	if err != nil {
		return engine.LeagueReport{}, err
	}
	return report.Select(league.Query{Summary: true})
}

type leagueSaveInput struct {
	Name string `json:"name" jsonschema:"Имя нового файла .json без пути"`
}

type leagueCompareInput struct {
	From string `json:"from,omitempty" jsonschema:"Исходный снимок из pob_league_list либо current или 1.0.0"`
	To   string `json:"to,omitempty" jsonschema:"Целевой снимок из pob_league_list либо current или 1.0.0"`
	league.Query
}

// Эти команды работают только с локальными таблицами и никогда не открывают
// пользовательскую сессию, даже когда MCP запущен через редактор.
func addLeagueTools(server *mcp.Server, endpoint string) {
	addRuleTools(server)
	archive := leaguefiles.ProfileArchive(endpoint)
	no := false
	read := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}
	mcp.AddTool(server, &mcp.Tool{Name: "pob_audit", Description: "Проверить XML без изменения сессии. expected — эталонные показатели, absolute и relative — допуски. Без эталонов возвращает uncompared.", Annotations: read},
		func(ctx context.Context, _ *mcp.CallToolRequest, in engine.AuditInput) (*mcp.CallToolResult, engine.AuditReport, error) {
			result, err := engine.Audit(ctx, in)
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: leagueReview, Description: "Проверить перенос XML сборки и этапов плана на текущую лигу. Возвращает конфликты и код проверки без записи файлов и изменения редактора.", Annotations: read},
		func(ctx context.Context, _ *mcp.CallToolRequest, in leagueReviewInput) (*mcp.CallToolResult, engine.LeagueReport, error) {
			result, err := reviewLeague(ctx, archive, in)
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: coverageDiff, Description: "Сравнить два отчёта pob_coverage_build. Передайте объекты from и to. Исчезнувшее сообщение не гарантирует исправление.", Annotations: read},
		func(_ context.Context, _ *mcp.CallToolRequest, in engine.CoveragePair) (*mcp.CallToolResult, engine.CoverageChanges, error) {
			report, err := engine.CompareCoverage(in)
			return nil, report, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: coverageBuild, Description: "Проверить активный вариант переданного XML без изменения сессии. Вернуть показатели и сообщения по источникам. Отсутствие пропусков не подтверждает точность.", Annotations: read},
		func(ctx context.Context, _ *mcp.CallToolRequest, in engine.CoverageBuildInput) (*mcp.CallToolResult, engine.BuildCoverage, error) {
			report, err := engine.CheckCoverage(ctx, in)
			return nil, report, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: coverageList, Description: "Найти узлы дерева по тексту, номеру и полноте разбора. Без фильтров возвращает узлы с пропусками, по 25 на страницу.", Annotations: read},
		func(_ context.Context, _ *mcp.CallToolRequest, in native.CoverageQuery) (*mcp.CallToolResult, native.CoveragePage, error) {
			page, err := native.ListCoverage(in)
			return nil, page, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: leagueCoverage, Description: "Сводка разбора всех пассивов и наличия данных для умений, поддержек и баз предметов. Не является сверкой с игрой.", Annotations: read},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, engine.CatalogCoverage, error) {
			result, err := engine.CatalogReport()
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: leagueVersion, Description: "Получить лигу, версии дерева и клиента и редакцию формул локального движка.", Annotations: read},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, league.Version, error) {
			return nil, engine.LeagueVersion(), nil
		})
	mcp.AddTool(server, &mcp.Tool{Name: leagueList, Description: "Показать текущий выпуск GGG, архив дерева и имена JSON в папке снимков. Содержимое проверяется при сравнении.", Annotations: read},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, leaguefiles.List, error) {
			result, err := archive.List()
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: leagueSnapshot, Description: "Сохранить каталог текущей лиги без сборок и заметок в новый JSON в папке снимков. Перезапись исключена.", Annotations: &mcp.ToolAnnotations{OpenWorldHint: &no, DestructiveHint: &no}},
		func(ctx context.Context, _ *mcp.CallToolRequest, in leagueSaveInput) (*mcp.CallToolResult, league.Version, error) {
			version, err := archive.Save(ctx, in.Name, nil)
			return nil, version, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: leagueCompare, Description: "Сравнить два выпуска данных GGG по ID. Укажите from или to либо оба. Пропущенная сторона — current. Для обзора задайте summary=true. По умолчанию до 20 записей, следующая страница с offset=page.nextOffset. Без переноса XML.", Annotations: read},
		func(ctx context.Context, _ *mcp.CallToolRequest, in leagueCompareInput) (*mcp.CallToolResult, engine.LeagueReport, error) {
			if !in.Summary && in.Limit == 0 {
				in.Limit = 20
			}
			report, err := leaguefiles.Reader(archive.Read).Compare(ctx, in.From, in.To, in.Query)
			return nil, report, err
		})
}
