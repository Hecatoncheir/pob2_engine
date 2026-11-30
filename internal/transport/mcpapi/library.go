package mcpapi

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Hecatoncheir/pob2_engine/internal/application"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type libraryView struct {
	Revision string         `json:"revision"`
	Settings map[string]any `json:"settings"`
}

func addLibraryMetadataTool(server *mcp.Server, reader application.LibraryReader, timeout time.Duration) {
	mcp.AddTool(server, &mcp.Tool{Name: "get_library_metadata", Description: "Получить метаданные профиля библиотеки PoB II",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, libraryView, error) {
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			result, err := reader.LibraryMetadata(ctx)
			if err != nil {
				return nil, libraryView{}, err
			}
			view := libraryView{Revision: result.Revision}
			err = json.Unmarshal(result.Settings, &view.Settings)
			return nil, view, err
		})
}
