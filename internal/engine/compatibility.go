package engine

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
)

const supportScope = "Проверены типы основного умения и ограничения поддержек по таблицам клиента. Условия боя и взаимодействия между поддержками проверены частично."

func (c *Calculator) usedFamilies(gems []build.Gem) map[string]bool {
	ids := map[string]bool{}
	for _, g := range gems {
		if gamedata.UnobtainableReason(g.ID) == "" {
			ids[c.family(g.ID)] = true
		}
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
	result.Sockets = knownSockets(gems)
	if fullSockets(gems) {
		result.SupportIDs = []string{}
	} else {
		result.SupportIDs = c.matchingSupports(gems, used)
	}
	if id := target.SupportID; id != "" {
		result.Candidate = c.supportCandidate(gems, id, used)
	}
	return result, ctx.Err()
}

func knownSockets(gems []build.Gem) *build.SupportSockets {
	if len(gems) == 0 || gems[0].SupportSockets == nil {
		return nil
	}
	count := uint32(*gems[0].SupportSockets)
	result := &build.SupportSockets{Capacity: &count, SupportCount: uint32(len(gems) - 1), MaxSupportGems: count, SupportsAllowed: count > 0}
	for _, g := range gems[1:] {
		if g.Enabled {
			result.EnabledSupportCount++
		}
	}
	return result
}

func (c *Calculator) supportCandidate(gems []build.Gem, id string, used map[string]bool) *build.SupportEligibility {
	if fullSockets(gems) {
		return &build.SupportEligibility{SupportID: id, Reason: "Нет свободных ячеек поддержки.", ReasonCode: "NO_FREE_SOCKET"}
	}
	_, reason := c.supportRule(gems, id, used)
	result := &build.SupportEligibility{SupportID: id, Compatible: reason == "", Reason: reason}
	if reason == "" {
		return result
	}
	result.ReasonCode = "NOT_ELIGIBLE"
	if _, known := c.rules[id]; !known {
		result.ReasonCode = "UNKNOWN_RULE"
	}
	return result
}

func (w *Workbench) supportOptions(ctx context.Context, a row) (row, error) {
	target := build.SkillSupportTarget{GroupID: uint32(num(a, "groupId")), TargetIndex: uint32(max(1, num(a, "targetIndex"))), SupportID: str(a, "supportId")}
	result, err := w.CompatibleSupports(ctx, w.doc, target)
	if err != nil {
		return nil, err
	}
	return row{"source": source, "warnings": []string{supportScope}, "scope": result.Scope, "supportIds": result.SupportIDs,
		"effectId": result.EffectID, "existingSupportIds": result.ExistingSupportIDs, "candidate": result.Candidate, "sockets": result.Sockets}, nil
}
func fullSockets(gems []build.Gem) bool {
	return len(gems) > 0 && gems[0].SupportSockets != nil && len(gems)-1 >= *gems[0].SupportSockets
}

func (c *Calculator) matchingSupports(gems []build.Gem, used map[string]bool) []string {
	ids := []string{}
	for _, g := range c.Gems {
		if !g.Support || g.unavailable() {
			continue
		}
		if _, reason := c.supportRule(gems, g.ID, used); reason == "" {
			ids = append(ids, g.ID)
		}
	}
	return ids
}
