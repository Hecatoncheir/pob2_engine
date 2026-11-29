package pob

import (
	"context"
	"encoding/json"
)

func (c *Calculator) GenerateBuild(ctx context.Context, classID *uint32, level uint32) (string, error) {
	args := map[string]any{"level": level}
	if classID != nil {
		args["classId"] = *classID
	}
	return c.generateXML(ctx, "createBuild", args)
}

func (c *Calculator) GenerateCharacter(ctx context.Context, character json.RawMessage) (string, error) {
	return c.generateXML(ctx, "importCharacter", map[string]any{"character": character})
}

func (c *Calculator) OriginalCatalog(ctx context.Context, kind, query string, offset, limit int) (json.RawMessage, error) {
	session, err := NewWorkbench(ctx, c.installation)
	if err != nil {
		return nil, err
	}
	defer session.Close()
	result, err := session.Call(ctx, "getCatalog", map[string]any{
		"kind": kind, "query": query, "offset": offset, "limit": limit,
	})
	return result.Result, err
}

func (c *Calculator) generateXML(ctx context.Context, method string, arguments map[string]any) (string, error) {
	// Импорт персонажа запускается в отдельном Lua, чтобы сохранить другие расчёты.
	session, err := NewWorkbench(ctx, c.installation)
	if err != nil {
		return "", err
	}
	defer session.Close()
	if _, err := session.Call(ctx, method, arguments); err != nil {
		return "", err
	}
	result, err := session.Call(ctx, "exportBuild", nil)
	if err != nil {
		return "", err
	}
	var exported struct {
		XML string `json:"xml"`
	}
	err = json.Unmarshal(result.Result, &exported)
	return exported.XML, err
}
