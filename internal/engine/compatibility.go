package engine

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

const supportScope = "Проверены типы основного умения и ограничения поддержек по таблицам клиента. Условия боя и взаимодействия между поддержками проверены частично."

func (c *Calculator) usedFamilies(gems []build.Gem) map[string]bool {
	ids := map[string]bool{}
	for _, g := range gems {
		ids[c.family(g.ID)] = true
	}
	return ids
}

func (c *Calculator) CompatibleSupports(ctx context.Context, d *build.Document, target build.SkillSupportTarget) (build.CompatibleSupports, error) {
	var result build.CompatibleSupports
	m, err := d.Model()
	if err != nil {
		return result, err
	}
	if target.GroupID == 0 || int(target.GroupID) > len(m.Groups) {
		return result, fmt.Errorf("укажите группу камней")
	}
	gems := m.Groups[target.GroupID-1].Gems
	if target.TargetIndex != 1 || len(gems) == 0 {
		return result, fmt.Errorf("выберите первое умение группы")
	}
	result.EffectID = gems[0].ID
	result.Scope = "skill_types"
	used := c.usedFamilies(gems[1:])
	for _, g := range gems[1:] {
		result.ExistingSupportIDs = append(result.ExistingSupportIDs, g.ID)
	}
	result.SupportIDs = c.matchingSupports(result.EffectID, used)
	if id := target.SupportID; id != "" {
		_, reason := c.supportRule(result.EffectID, id, used)
		result.Candidate = &build.SupportEligibility{SupportID: id, Compatible: reason == "", Reason: reason}
		if reason != "" {
			result.Candidate.ReasonCode = "NOT_ELIGIBLE"
		}
	}
	return result, ctx.Err()
}

func (w *Workbench) supportOptions(ctx context.Context, a row) (row, error) {
	target := build.SkillSupportTarget{GroupID: uint32(num(a, "groupId")), TargetIndex: uint32(max(1, num(a, "targetIndex"))), SupportID: str(a, "supportId")}
	result, err := w.CompatibleSupports(ctx, w.doc, target)
	if err != nil {
		return nil, err
	}
	return row{"source": source, "warnings": []string{supportScope}, "scope": result.Scope, "supportIds": result.SupportIDs,
		"effectId": result.EffectID, "existingSupportIds": result.ExistingSupportIDs, "candidate": result.Candidate}, nil
}
func (c *Calculator) matchingSupports(active string, used map[string]bool) []string {
	ids := []string{}
	for _, g := range c.Gems {
		if !g.Support || hiddenName(g.Name, g.RU) {
			continue
		}
		if _, reason := c.supportRule(active, g.ID, used); reason == "" {
			ids = append(ids, g.ID)
		}
	}
	return ids
}
