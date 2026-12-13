package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

const unverified = "Совместимость не проверена. Список для ручного выбора. Оценка одного попадания доступна только для Rapid Casting I."

func (c *Calculator) supportIDs() []string {
	ids := []string{}
	for _, g := range c.Gems {
		if g.Support && !hiddenName(g.Name, g.RU) {
			ids = append(ids, g.ID)
		}
	}
	return ids
}

func (w *Workbench) supports(ctx context.Context, method string, a row) (row, error) {
	r := row{"source": source, "warnings": []string{unverified}}
	if method == "getCompatibleSupports" {
		r["supportIds"] = w.supportIDs()
		r["scope"] = "unverified"
		return r, nil
	}
	ids := []string{str(a, "supportId")}
	if method == "compareSupports" {
		ids = nil
		values, _ := a["supportIds"].([]any)
		for _, v := range values {
			if s, ok := v.(string); ok {
				ids = append(ids, s)
			}
		}
	}
	result, err := w.compareDraft(ctx, w.doc, num(a, "groupId"), num(a, "targetIndex"), ids)
	if err != nil {
		return nil, err
	}
	r["before"], r["effectId"] = result.Before, result.EffectID
	if method == "previewSupport" {
		r["after"] = result.Results[0].After
	} else {
		r["results"] = result.Results
	}
	return r, nil
}

func (c *Calculator) CompareSupports(ctx context.Context, d *build.Document, draft build.SupportDraft) (build.SupportComparison, error) {
	if err := draft.Validate(); err != nil {
		return build.SupportComparison{}, err
	}
	doc, err := c.ResolveSkillGroup(ctx, d, build.SkillGroupEdit{GroupID: draft.GroupID, Gems: draft.Gems})
	if err != nil {
		return build.SupportComparison{}, err
	}
	return c.compareDraft(ctx, doc, draft.GroupID, draft.TargetIndex, draft.SupportIDs)
}

func (c *Calculator) compareDraft(ctx context.Context, d *build.Document, group, target int, ids []string) (build.SupportComparison, error) {
	var result build.SupportComparison
	m, err := d.Model()
	if err != nil {
		return result, err
	}
	if group == 0 {
		group = len(m.Groups)
	}
	if target != 1 || group < 1 || group > len(m.Groups) || len(m.Groups[group-1].Gems) == 0 {
		return result, fmt.Errorf("выберите первый активный камень группы")
	}
	m.MainGroup = group
	result.EffectID = m.Groups[group-1].Gems[0].ID
	result.Before, err = c.hitDPS(ctx, m)
	if err != nil {
		return result, err
	}
	for _, id := range ids {
		variant, err := c.variant(ctx, m, result.Before, id)
		if err != nil {
			return result, err
		}
		result.Results = append(result.Results, variant)
	}
	return result, nil
}

func (c *Calculator) hitDPS(ctx context.Context, m build.Model) (*float64, error) {
	r, err := c.calculateModel(ctx, m, calculation.Result{Stats: map[string]float64{}})
	if err != nil {
		return nil, err
	}
	v, ok := r.Stats["HitDPS"]
	if !ok {
		return nil, nil
	}
	return &v, nil
}

func (c *Calculator) variant(ctx context.Context, m build.Model, before *float64, id string) (build.SupportComparisonResult, error) {
	r := build.SupportComparisonResult{SupportID: id, Warnings: []string{unverified}}
	index := m.MainGroup - 1
	gems := m.Groups[index].Gems
	_, known := c.speed[id]
	if before == nil || !known || slices.ContainsFunc(gems, func(g build.Gem) bool { return g.ID == id }) {
		r.Error = &build.SupportComparisonError{Code: "UNSUPPORTED", Message: "Нужны время применения, базовый урон камня и поддержка с известным эффектом, которой ещё нет в группе."}
		return r, nil
	}
	m.Groups = slices.Clone(m.Groups)
	m.Groups[index].Gems = append(slices.Clone(gems), build.Gem{ID: id, Enabled: true, Level: 1})
	after, err := c.hitDPS(ctx, m)
	if err != nil || after == nil {
		return r, err
	}
	delta := *after - *before
	r.After, r.Delta = after, &delta
	return r, nil
}
