package mcpapi

import (
	"context"
	"time"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type historyInput struct {
	Action           string `json:"action" jsonschema:"undo или redo"`
	ExpectedRevision uint64 `json:"expected_revision"`
	RequestID        string `json:"request_id"`
}

func addHistoryTools(server *mcp.Server, commands application.BuildCommands, reader application.HistoryReader, session string, timeout time.Duration) {
	mcp.AddTool(server, &mcp.Tool{Name: "get_build_history", Description: "Получить счётчики отмены и повтора для текущей ревизии",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, application.BuildHistory, error) {
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			result, err := reader.History(ctx, session)
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "move_build_history", Description: "Отменить или повторить правку в общей сессии",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true}, OutputSchema: calculationOutputSchema[application.SnapshotView]()},
		func(ctx context.Context, _ *mcp.CallToolRequest, input historyInput) (*mcp.CallToolResult, application.SnapshotView, error) {
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			value, err := commands.Apply(ctx, application.ApplyBuild{
				SessionID: session, ExpectedRevision: input.ExpectedRevision, RequestID: input.RequestID, HistoryAction: input.Action,
			})
			return snapshotResult(value, err)
		})
}
