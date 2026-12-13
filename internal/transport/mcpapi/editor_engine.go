package mcpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const engineActivity = "pob_editor_engine_activity"

type EditorEngineTarget struct {
	Operation        int    `json:"operation"`
	Profile          string `json:"profile"`
	Session          string `json:"session"`
	RuntimeDirectory string `json:"runtimeDirectory"`
	DataDirectory    string `json:"dataDirectory"`
}

type connectEditorEngine func(context.Context, EditorEngineTarget) (context.Context, io.Closer, error)

type EditorEngine struct {
	Commands application.Commands
	Connect  connectEditorEngine
}

func (e *localEditor) routeEngineCommand(connect connectEditorEngine) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
			call, ok := request.(*mcp.CallToolRequest)
			if method != "tools/call" || !ok || call.Params == nil || editorSupports(call.Params.Name) || leagueTool(call.Params.Name) {
				return next(ctx, method, request)
			}
			return e.invokeEngine(ctx, connect, next, method, call)
		}
	}
}

func (e *localEditor) invokeEngine(ctx context.Context, connect connectEditorEngine, next mcp.MethodHandler, method string, call *mcp.CallToolRequest) (result mcp.Result, failure error) {
	if err := e.lock(ctx); err != nil {
		return workbenchFailure("TIMEOUT", err), nil
	}
	defer e.unlock()
	target, err := e.beginEngine(ctx, call.Params)
	if err != nil {
		return workbenchFailure("ENGINE_UNAVAILABLE", err), nil
	}
	token := e.token
	defer func() { e.finishEngine(ctx, token, target.Operation, result, failure) }()
	targetContext, lease, err := connect(ctx, target)
	if err != nil {
		result = workbenchFailure("ENGINE_UNAVAILABLE", err)
		return result, nil
	}
	defer lease.Close()
	return next(targetContext, method, call)
}

func (e *localEditor) beginEngine(ctx context.Context, call *mcp.CallToolParamsRaw) (EditorEngineTarget, error) {
	var target EditorEngineTarget
	reply, err := e.call(ctx, engineActivity, map[string]any{
		"action": "begin", "tool": call.Name, "write": engineWrite(call),
	})
	if err != nil {
		return target, err
	}
	if err := json.Unmarshal(reply.Result, &target); err != nil || target.Operation <= 0 || target.Session == "" || target.Profile == "" {
		return target, errors.New("окно PoB II не указало активную сессию")
	}
	return target, nil
}

func engineWrite(call *mcp.CallToolParamsRaw) bool {
	switch call.Name {
	case "rename_build", "import_build", "edit_build", "calculate_build", "move_build_history":
		return true
	case "update":
		var arguments struct{ Apply bool }
		return json.Unmarshal(call.Arguments, &arguments) == nil && arguments.Apply
	default:
		return false
	}
}

func (e *localEditor) finishEngine(ctx context.Context, token string, operation int, result mcp.Result, failure error) {
	endpoint, err := e.readEndpoint()
	if err != nil || endpoint.Token != token {
		return
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	defer cancel()
	call, ok := result.(*mcp.CallToolResult)
	args := map[string]any{
		"action": "finish", "operation": operation,
		"failed": failure != nil || !ok || call == nil || call.IsError,
	}
	if ok && call != nil && !call.IsError {
		summary, revision := engineSummary(call.StructuredContent)
		args["summary"] = summary
		if revision > 0 {
			args["revision"] = revision
		}
	}
	reply, err := e.post(finish, endpoint, editorRequest{Tool: engineActivity, Arguments: args})
	if err == nil && reply.Error == nil {
		e.revision = &reply.Revision
	}
}

type engineMetrics struct {
	Status string             `json:"status,omitempty"`
	Stats  map[string]float64 `json:"stats,omitempty"`
}

type engineMetricsSource struct {
	Status string
	Stats  map[string]any
}

func (m engineMetricsSource) visible() engineMetrics {
	stats := make(map[string]float64)
	for _, key := range []string{"TotalDPS", "CombinedDPS", "FullDPS", "dps", "Life", "EnergyShield", "Mana"} {
		if value, ok := m.Stats[key].(float64); ok {
			stats[key] = value
		}
	}
	return engineMetrics{Status: m.Status, Stats: stats}
}

func engineSummary(value any) (map[string]engineMetrics, uint64) {
	var output struct {
		Revision   uint64
		Build      struct{ Calculation engineMetricsSource }
		Report     engineMetricsSource
		Comparison struct{ Before, After engineMetricsSource }
	}
	raw, err := json.Marshal(value)
	if err != nil || json.Unmarshal(raw, &output) != nil {
		return nil, 0
	}
	candidates := map[string]engineMetrics{
		"calculation": output.Build.Calculation.visible(),
		"report":      output.Report.visible(),
		"before":      output.Comparison.Before.visible(),
		"after":       output.Comparison.After.visible(),
	}
	summary := make(map[string]engineMetrics)
	for key, metrics := range candidates {
		if metrics.Status != "" || len(metrics.Stats) != 0 {
			summary[key] = metrics
		}
	}
	return summary, output.Revision
}
