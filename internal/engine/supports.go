package engine

import (
	"context"
	"fmt"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

func (w *Workbench) supports(ctx context.Context, method string, a row) (row, error) {
	r := row{"source": source, "warnings": []string{supportScope}}
	if method == "getCompatibleSupports" {
		return w.supportOptions(ctx, a)
	}
	ids := supportIDs(method, a)
	result, err := w.compareDraft(ctx, w.doc, num(a, "groupId"), num(a, "targetIndex"), ids)
	if err != nil {
		return nil, err
	}
	r["before"], r["effectId"] = result.Before, result.EffectID
	if len(result.Results) > 0 {
		r["warnings"] = result.Results[0].Warnings
	}
	if method == "previewSupport" {
		if problem := result.Results[0].Error; problem != nil {
			r["warnings"] = []string{problem.Message}
		}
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
	rotation := compareArmourRotation(m) || usesEventSupport(m, ids)
	result.Before, err = c.hitDPS(ctx, m, rotation)
	if err != nil {
		return result, err
	}
	for _, id := range ids {
		variant, err := c.variant(ctx, m, result.Before, id, rotation)
		if err != nil {
			return result, err
		}
		result.Results = append(result.Results, variant)
	}
	return result, nil
}

// Оба варианта сравниваем по одной метрике, в том числе если поддержка
// запрещает разрушение. Иначе изменение длительности эффекта дало бы ноль.
func compareArmourRotation(m build.Model) bool {
	return usesArmourBreak(m) || m.Config["enemyBrokenArmour"].Value == "true" ||
		configured(m, "enemyArmourBreak", 0) > 0
}

// Если хотя бы один вариант зависит от событий, общая точка отсчёта
// тоже должна учитывать всю ротацию, включая исходную группу без поддержки.
func usesEventSupport(m build.Model, ids []string) bool {
	if slices.ContainsFunc(ids, eventSupport) {
		return true
	}
	for _, group := range m.Groups {
		for _, gem := range group.Gems {
			if gem.Enabled && eventSupport(gem.ID) {
				return true
			}
		}
	}
	return false
}

func eventSupport(id string) bool {
	p, ok := supportPart(id)
	if !ok {
		return false
	}
	switch p.ID {
	case "SupportSpectralVolleyPlayer", "SupportSpectralStaggershotPlayer", "SupportSpectralTwinshotPlayer":
		return true
	case "SupportJaggedGroundPlayer", "SupportJaggedGroundPlayerTwo", "SupportJaggedGroundThreePlayer":
		return true
	case "SupportQuillburstPlayer", "SupportBarbsPlayer", "SupportBarbsPlayerTwo", "SupportBarbsPlayerThree":
		return true
	case "SupportPerfectionPlayer", "SupportPerfectEndurancePlayer", "SupportWindowOfOpportunityPlayer", "SupportWindowOfOpportunityPlayerTwo":
		return true
	case "SupportUruksSmeltingPlayer", "SupportTumultPlayer", "SupportRendingApexPlayer", "SupportCorrosionPlayer", "SupportStyrnsFerocity", "SupportBrittleArmourPlayer", "SupportBreachlordsRift":
		return true
	}
	return p.Stats["consume_%_of_maximum_mana_flask_charges_on_skill_use"] > 0 || p.Stats["consume_%_of_maximum_life_flask_charges_on_skill_use"] > 0
}

func (c *Calculator) hitDPS(ctx context.Context, m build.Model, rotation bool) (*float64, error) {
	r, err := c.calculateModel(ctx, m, calculation.Result{Stats: map[string]float64{}})
	if err != nil {
		return nil, err
	}
	v, ok := r.Stats["TotalDPS"]
	if !ok {
		return nil, nil
	}
	if rotation {
		if total, exists := r.Stats["FullDPS"]; exists {
			return &total, nil
		}
		return nil, nil
	}
	return &v, nil
}

func (c *Calculator) variant(ctx context.Context, m build.Model, before *float64, id string, rotation bool) (build.SupportComparisonResult, error) {
	r := build.SupportComparisonResult{SupportID: id, Warnings: []string{supportScope}}
	if rotation {
		r.Warnings = append(r.Warnings, "Сравнивается DPS всей ротации за выбранное время боя с учётом состояний цели и расходов.")
	}
	index := m.MainGroup - 1
	gems := m.Groups[index].Gems
	if fullSockets(gems) {
		r.Error = &build.SupportComparisonError{Code: "NO_FREE_SOCKET", Message: "Нет свободных ячеек поддержки."}
		return r, nil
	}
	rule, reason := c.supportRule(gems[0].ID, id, c.usedFamilies(gems[1:]))
	if reason != "" {
		r.Error = &build.SupportComparisonError{Code: "INCOMPATIBLE", Message: reason}
		return r, nil
	}
	if before == nil || len(rule.Effects) == 0 && !mappedSupport(id) {
		r.Error = &build.SupportComparisonError{Code: "UNSUPPORTED", Message: "Нет расчёта DPS умения или эффекта этой поддержки."}
		return r, nil
	}
	m.Groups = slices.Clone(m.Groups)
	m.Groups[index].Gems = append(slices.Clone(gems), build.Gem{ID: id, Enabled: true, Level: 1})
	after, err := c.hitDPS(ctx, m, rotation)
	if err != nil || after == nil {
		return r, err
	}
	delta := *after - *before
	r.After, r.Delta = after, &delta
	return r, nil
}
func supportIDs(method string, a row) []string {
	if method != "compareSupports" {
		return []string{str(a, "supportId")}
	}
	var ids []string
	values, _ := a["supportIds"].([]any)
	for _, value := range values {
		if id, ok := value.(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}
