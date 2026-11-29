package pob

import (
	"context"
	"encoding/json"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func (c *Calculator) CompatibleSupports(ctx context.Context, doc *build.Document, target build.SkillSupportTarget) (build.CompatibleSupports, error) {
	xml, err := doc.ExportWithoutProgression()
	if err != nil {
		return build.CompatibleSupports{}, err
	}
	worker, err := NewWorkbench(ctx, c.installation)
	if err != nil {
		return build.CompatibleSupports{}, err
	}
	defer worker.Close()
	if _, err := worker.Call(ctx, "loadBuild", map[string]any{"xml": pobXML.Replace(string(xml))}); err != nil {
		return build.CompatibleSupports{}, err
	}
	args := map[string]any{"groupId": target.GroupID, "targetIndex": target.TargetIndex}
	if target.SupportID != "" {
		args["supportId"] = target.SupportID
	}
	result, err := worker.Call(ctx, "getCompatibleSupports", args)
	if err != nil {
		return build.CompatibleSupports{}, err
	}
	var supports build.CompatibleSupports
	err = json.Unmarshal(result.Result, &supports)
	return supports, err
}
