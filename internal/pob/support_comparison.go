package pob

import (
	"context"
	"encoding/json"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func (c *Calculator) CompareSupports(ctx context.Context, doc *build.Document, draft build.SupportDraft) (build.SupportComparison, error) {
	xml, err := doc.ExportWithoutProgression()
	if err != nil {
		return build.SupportComparison{}, err
	}
	worker, err := NewWorkbench(ctx, c.installation)
	if err != nil {
		return build.SupportComparison{}, err
	}
	defer worker.Close()
	gems := supportDraftGems(draft.Gems)
	args := map[string]any{"gems": gems}
	if draft.GroupID != 0 {
		args["groupId"] = draft.GroupID
	}
	group, err := worker.LoadSkillDraft(ctx, pobXML.Replace(string(xml)), args)
	if err != nil {
		return build.SupportComparison{}, err
	}
	result, err := worker.Call(ctx, "compareSupports", map[string]any{
		"groupId": group, "gems": gems, "targetIndex": draft.TargetIndex, "supportIds": draft.SupportIDs,
	})
	if err != nil {
		return build.SupportComparison{}, err
	}
	var comparison build.SupportComparison
	err = json.Unmarshal(result.Result, &comparison)
	return comparison, err
}

func supportDraftGems(gems []build.SkillGroupGem) []map[string]any {
	result := make([]map[string]any, len(gems))
	for i, gem := range gems {
		value := map[string]any{"id": gem.ID, "level": gem.Level, "quality": gem.Quality}
		if gem.Enabled != nil {
			value["enabled"] = *gem.Enabled
		}
		if gem.SourceIndex != 0 {
			value["sourceIndex"] = gem.SourceIndex
		}
		result[i] = value
	}
	return result
}

func (s *Workbench) LoadSkillDraft(ctx context.Context, xml string, args map[string]any) (int, error) {
	if _, err := s.Call(ctx, "loadBuild", map[string]any{"xml": xml}); err != nil {
		return 0, err
	}
	operation := "addSkillGroup"
	if args["groupId"] != nil {
		operation = "updateSkillGroup"
	}
	edited, err := s.Call(ctx, operation, args)
	if err != nil {
		return 0, err
	}
	var group struct {
		ID int `json:"groupId"`
	}
	err = json.Unmarshal(edited.Result, &group)
	return group.ID, err
}
