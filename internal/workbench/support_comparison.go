package workbench

import (
	"context"
	"encoding/json"

	"github.com/Hecatoncheir/pob2_engine/internal/pob"
)

func (s *Service) compareSupports(ctx context.Context, args map[string]any) (_ pob.WorkbenchResult, err error) {
	defer s.finishPreview(&err)
	preview, err := s.preparePreview(ctx, args)
	if err != nil {
		return pob.WorkbenchResult{}, err
	}
	result, err := preview.worker.Call(ctx, "compareSupports", map[string]any{
		"groupId": preview.group, "targetIndex": args["targetIndex"], "gems": args["gems"], "supportIds": args["supportIds"],
	})
	if err != nil {
		return pob.WorkbenchResult{}, err
	}
	var comparison map[string]any
	if err := json.Unmarshal(result.Result, &comparison); err != nil {
		return pob.WorkbenchResult{}, err
	}
	comparison["revision"] = preview.revision
	comparison["xmlSha256"] = preview.xmlSHA256
	return workbenchResult(preview.revision, comparison)
}
