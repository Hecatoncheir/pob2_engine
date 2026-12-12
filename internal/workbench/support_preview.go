package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/engine"
)

type preparedPreview struct {
	worker    *engine.Workbench
	revision  int
	draft     string
	group     int
	xmlSHA256 string
}

func (s *Service) compatibleSupports(ctx context.Context, arguments map[string]any) (_ engine.WorkbenchResult, err error) {
	if arguments["supportId"] != nil && arguments["targetIndex"] == nil {
		return engine.WorkbenchResult{}, failure("INVALID_REQUEST", errors.New("для проверки поддержки укажите targetIndex"))
	}
	defer s.finishPreview(&err)
	preview, err := s.preparePreview(ctx, arguments)
	if err != nil {
		return engine.WorkbenchResult{}, err
	}
	supports, err := preview.worker.Call(ctx, "getCompatibleSupports", map[string]any{
		"groupId": preview.group, "targetIndex": arguments["targetIndex"], "supportId": arguments["supportId"],
	})
	supports.Revision = preview.revision
	return supports, err
}

func (s *Service) previewSupport(ctx context.Context, args map[string]any) (_ engine.WorkbenchResult, err error) {
	supportID := args["supportId"].(string)
	updated, err := addPreviewSupport(args["gems"].([]any), supportID)
	if err != nil {
		return engine.WorkbenchResult{}, err
	}
	defer s.finishPreview(&err)
	preview, err := s.preparePreview(ctx, args)
	if err != nil {
		return engine.WorkbenchResult{}, err
	}
	result, err := preview.worker.Call(ctx, "previewSupport", map[string]any{
		"groupId": preview.group, "targetIndex": args["targetIndex"], "supportId": supportID, "gems": updated,
	})
	if err != nil {
		return engine.WorkbenchResult{}, err
	}
	return previewSupportResult(preview.revision, result.Result)
}

func (s *Service) preparePreview(ctx context.Context, args map[string]any) (*preparedPreview, error) {
	export, err := s.session.Call(ctx, "exportBuild", nil)
	if err != nil {
		return nil, err
	}
	if expected, ok := args["expectedRevision"].(float64); ok && expected != float64(export.Revision) {
		return nil, failure("STALE_REVISION", errors.New("ревизия рабочей копии изменилась"))
	}
	arguments := map[string]any{"gems": args["gems"], "groupId": args["groupId"]}
	draft, err := json.Marshal(arguments)
	if err != nil {
		return nil, err
	}
	if s.preview != nil && s.preview.revision == export.Revision && s.preview.draft == string(draft) {
		return s.preview, nil
	}
	return s.loadPreview(ctx, export, string(draft), arguments)
}

func (s *Service) loadPreview(ctx context.Context, export engine.WorkbenchResult, draft string, arguments map[string]any) (*preparedPreview, error) {
	if s.preview == nil {
		worker, err := engine.NewWorkbench(ctx)
		if err != nil {
			return nil, err
		}
		s.preview = &preparedPreview{worker: worker}
	}
	var document struct {
		XML string `json:"xml"`
	}
	if err := json.Unmarshal(export.Result, &document); err != nil {
		return nil, err
	}
	group, err := s.preview.worker.LoadSkillDraft(ctx, document.XML, arguments)
	if err != nil {
		return nil, err
	}
	s.preview.revision, s.preview.draft, s.preview.group = export.Revision, draft, group
	hash := sha256.Sum256([]byte(document.XML))
	s.preview.xmlSHA256 = hex.EncodeToString(hash[:])
	return s.preview, nil
}

func addPreviewSupport(gems []any, supportID string) ([]map[string]any, error) {
	updated := make([]map[string]any, 0, len(gems)+1)
	for i, raw := range gems {
		gem := raw.(map[string]any)
		if gem["id"] == supportID {
			return nil, failure("INVALID_REQUEST", errors.New("эта поддержка уже есть в группе"))
		}
		copy := maps.Clone(gem)
		copy["sourceIndex"] = i + 1
		updated = append(updated, copy)
	}
	return append(updated, map[string]any{"id": supportID, "level": 1, "quality": 0, "enabled": true}), nil
}

func previewSupportResult(revision int, result json.RawMessage) (engine.WorkbenchResult, error) {
	summary := struct {
		Before   *float64        `json:"before"`
		After    *float64        `json:"after"`
		Warnings json.RawMessage `json:"warnings"`
	}{Warnings: json.RawMessage("[]")}
	if err := json.Unmarshal(result, &summary); err != nil {
		return engine.WorkbenchResult{}, err
	}
	before, after := summary.Before, summary.After
	var delta *float64
	if before != nil && after != nil {
		change := *after - *before
		delta = &change
	}
	return workbenchResult(revision, map[string]any{
		"source": "ggg-native", "before": before, "after": after, "delta": delta, "warnings": summary.Warnings,
	})
}
