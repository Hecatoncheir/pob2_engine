package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/league"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

type LeagueReport struct {
	IssueDiff        *LeagueIssueDiff       `json:"issueDiff,omitempty"`
	Stages           []StageComparison      `json:"stages,omitempty"`
	ProgressionSteps int                    `json:"progressionSteps,omitempty"`
	Page             *league.Page           `json:"page,omitempty"`
	From             league.Version         `json:"from"`
	To               league.Version         `json:"to"`
	Changes          map[string]league.Diff `json:"changes"`
	Affected         []string               `json:"affected,omitempty"`
	Conflicts        []string               `json:"conflicts,omitempty"`
	Warnings         []string               `json:"warnings,omitempty"`
	Before           map[string]float64     `json:"before,omitempty"`
	After            map[string]float64     `json:"after,omitempty"`
	Status           string                 `json:"status,omitempty"`
	Preview          string                 `json:"preview,omitempty"`
	Copy             []byte                 `json:"-"`
}

type migration struct {
	*LeagueReport
	old     Baseline
	current league.Catalog
	edit    build.LeagueEdit
}

func (c *Calculator) CompareLeague(ctx context.Context, old Baseline, xml []byte) (LeagueReport, error) {
	if _, err := old.Catalog.Positions(); err != nil {
		return LeagueReport{}, err
	}
	target, err := c.LeagueCatalog()
	if err != nil {
		return LeagueReport{}, err
	}
	return c.review(ctx, old, target, xml)
}

func (c *Calculator) review(ctx context.Context, old Baseline, target league.Catalog, xml []byte) (LeagueReport, error) {
	r := CompareCatalogs(old.Catalog, target)
	if len(xml) > 0 && old.XML != "" {
		return r, fmt.Errorf("снимок уже содержит сборку. Выберите снимок без сборки для другого XML")
	}
	if old.XML != "" {
		xml = []byte(old.XML)
		r.Before = old.Stats
	}
	if len(xml) == 0 {
		return r, nil
	}
	doc, err := build.Parse(xml)
	if err != nil {
		return r, err
	}
	model, _ := doc.Model()
	if err = checkVersion(doc, model.TreeVersion, r.From.Tree, r.From.Revision); err != nil {
		return r, err
	}
	m := migration{&r, old, target, build.LeagueEdit{Tree: r.To.Tree, Revision: r.To.Revision, Nodes: map[int]int{}, Names: map[string]string{}}}
	ids, _ := old.Catalog.Positions()
	m.plan(c, model, ids)
	if len(r.Conflicts) > 0 {
		return r, nil
	}
	err = m.calculate(ctx, c, doc)
	return r, err
}

func (m *migration) plan(c *Calculator, model build.Model, ids map[int]string) {
	m.identity(model)
	for _, pos := range model.Nodes {
		m.node(model, pos, ids[pos])
	}
	for _, group := range model.Groups {
		for _, gem := range group.Gems {
			m.gem(gem)
		}
	}
	for _, item := range model.Items {
		m.item(c, item)
	}
	for _, change := range m.Changes["rules"].Entries {
		m.Affected = append(m.Affected, change.Name)
	}
}

func (m *migration) block(s string) { m.Conflicts = append(m.Conflicts, s) }

func (m *migration) identity(model build.Model) {
	name := model.Class
	m.edit.Class = m.identityIndex("classes", name, model.ClassID, m.old.Catalog.Classes, m.current.Classes)
	if model.AscendancyID == 0 && (model.Ascendancy == "" || model.Ascendancy == "None") {
		return
	}
	key := name + "/" + model.Ascendancy
	m.edit.Ascendancy = m.identityIndex("ascendancies", key, model.AscendancyID, m.old.Catalog.Ascendancies, m.current.Ascendancies)
}

func (m *migration) identityIndex(section, id string, old int, a, b league.Entries) int {
	if old == 0 || a[id].Index != old || b[id].Index == 0 || a[id].Kind != b[id].Kind {
		m.block("Не удалось однозначно определить класс или восхождение " + id)
		return 0
	}
	m.note(section, id)
	return b[id].Index
}

func (m *migration) note(section, id string) {
	for _, d := range m.Changes[section].Entries {
		if d.ID == id {
			m.Affected = append(m.Affected, fmt.Sprintf("%s (%s) — %s", d.Name, id, strings.Join(d.Fields, ", ")))
			return
		}
	}
}

func (m *migration) node(model build.Model, pos int, id string) {
	before := m.old.Catalog.Nodes[id]
	after, ok := m.current.Nodes[id]
	if !ok || before.Kind != after.Kind {
		m.block(fmt.Sprintf("Позиция %d — %s (%s). Узел отсутствует или изменил тип", pos, before.Name, id))
		return
	}
	if model.PassiveAttributes[fmt.Sprint(pos)] != "" {
		if p, err := native.Lookup(model.Class, m.edit.Ascendancy, after.Index); err != nil || !p.Choice {
			m.block(fmt.Sprintf("Позиция %d больше не поддерживает выбор характеристики", pos))
			return
		}
	}
	m.edit.Nodes[pos] = after.Index
	m.note("nodes", id)
	m.note("overrides", model.Class+"/"+id)
	m.note("overrides", model.Class+"/"+model.Ascendancy+"/"+id)
}

func (m *migration) gem(g build.Gem) {
	if reason := gamedata.UnobtainableReason(g.ID); reason != "" {
		m.block(reason)
		return
	}
	current, ok := m.current.Gems[g.ID]
	if !ok || !slices.Contains(current.Levels, g.Level) || unavailableName(current.Name) {
		m.block(fmt.Sprintf("Недоступен камень %s (%s) уровня %d", g.Name, g.ID, g.Level))
		return
	}
	old := m.old.Catalog.Gems[g.ID]
	effect := current.Parts[g.StatSet]
	if effect == "" || !m.sameAction(g, old, current) {
		m.block(fmt.Sprintf("Проверьте вариант %d камня %s", g.StatSet, g.Name))
		return
	}
	m.edit.Names[g.ID] = current.Name
	m.note("gems", g.ID)
}

func (m *migration) item(c *Calculator, it build.Item) {
	item := c.parseItem(it.Raw)
	old, known := m.old.Items[it.ID]
	if item.unverified || item.baseID == "" || (known && item.baseID != old) {
		m.block(fmt.Sprintf("Проверьте базу предмета %d — %s", it.ID, item.base))
		return
	}
	if m.From.Client != "" && m.old.Catalog.Items[item.baseID].Effects == "" {
		m.block(fmt.Sprintf("База предмета %d не найдена в старом каталоге", it.ID))
		return
	}
	m.note("items", item.baseID)
}

// Номера предметов локальны для этапа. Нельзя сопоставлять их со
// снаряжением текущего уровня по одному только номеру ячейки.
func (m *migration) stageReview(ctx context.Context, c *Calculator) build.LeagueStageReview {
	ids, _ := m.old.Catalog.Positions()
	return build.LeagueStageReview{
		Resolve: func(model build.Model) (build.LeagueEdit, error) {
			if err := ctx.Err(); err != nil {
				return build.LeagueEdit{}, err
			}
			r := LeagueReport{From: m.From, To: m.To, Changes: m.Changes}
			stage := migration{&r, Baseline{Catalog: m.old.Catalog}, m.current, build.LeagueEdit{Tree: m.To.Tree, Revision: m.To.Revision, Nodes: map[int]int{}, Names: map[string]string{}}}
			stage.plan(c, model, ids)
			if len(stage.Conflicts) > 0 {
				return build.LeagueEdit{}, fmt.Errorf("%s", strings.Join(stage.Conflicts, ". "))
			}
			for _, change := range stage.Affected {
				if !slices.Contains(m.Affected, change) {
					m.Affected = append(m.Affected, change)
				}
			}
			return stage.edit, nil
		},
		Check: func(model build.Model) error {
			_, detached := c.connected(model)
			if len(detached) > 0 {
				return fmt.Errorf("узел %d потерял путь от старта", detached[0])
			}
			return m.compareStage(ctx, c, model)
		},
	}
}

func (m *migration) calculate(ctx context.Context, c *Calculator, doc *build.Document) error {
	dst, steps, err := doc.WithLeaguePlan(m.edit, m.stageReview(ctx, c))
	if err != nil {
		m.block(err.Error())
		return nil
	}
	updated, err := dst.Model()
	if err != nil {
		return err
	}
	_, detached := c.connected(updated)
	for _, id := range detached {
		m.block(fmt.Sprintf("Узел %d потерял путь от старта. Выберите маршрут вручную", id))
	}
	if len(detached) != 0 {
		return nil
	}
	result, err := c.Calculate(ctx, dst)
	if err != nil {
		return err
	}
	data, err := dst.Export()
	if err != nil {
		return err
	}
	m.After, m.Status = result.Stats, result.Status
	m.IssueDiff = compareIssues(m.old.Issues, leagueIssues(result.Issues))
	m.Warnings = append(m.Warnings, messages(result.Issues)...)
	m.ProgressionSteps = steps
	m.Copy = data
	m.Preview = league.Hash([]any{m.old, m.To, data, m.Before, m.After, m.Stages, m.Affected, m.Warnings, m.IssueDiff})
	return nil
}

func (m *migration) sameAction(g build.Gem, old, current league.Entry) bool {
	if m.From.Client == "" {
		return true
	}
	return old.Kind == current.Kind && slices.Contains(old.Levels, g.Level) && old.Parts[g.StatSet] == current.Parts[g.StatSet]
}

// CompareCatalogs сравнивает только данные двух лиг. Формулы установленного
// движка нельзя применять к произвольному целевому снимку.
func CompareCatalogs(source, target league.Catalog) LeagueReport {
	r := LeagueReport{From: source.Version, To: target.Version, Changes: league.Compare(source, target)}
	if r.From.Client == r.To.Client && r.From.Revision != r.To.Revision {
		r.Warnings = append(r.Warnings, "Версия клиента совпадает. В отчёте показаны изменения расчёта и распознанных свойств.")
	}
	if r.From.Rules != "" && r.To.Rules != "" && r.From.Rules != r.To.Rules {
		r.Warnings = append(r.Warnings, "Выбраны разные пакеты YAML. Проверьте раздел правил и числовые изменения.")
	}
	if r.From.Client == "" || r.To.Client == "" {
		r.Warnings = append(r.Warnings, "Архив содержит только дерево GGG. Камни, предметы и правила расчёта не сравнивались.")
	}

	return r
}

func (r LeagueReport) Select(q league.Query) (LeagueReport, error) {
	diffs, page, err := q.Select(r.Changes)
	if err != nil {
		return LeagueReport{}, err
	}
	r.Changes = diffs
	r.Page = &page
	return r, nil
}
