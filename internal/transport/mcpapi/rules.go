package mcpapi

import (
	"context"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var ruleTools = map[string]string{
	"status":   "Действующий пакет, SHA-256 и проблемы загрузки.",
	"list":     "Список формул и версия пакета.",
	"get":      "Описание и тесты формулы по id.",
	"test":     "Выполнить все примеры пакета и проверить ожидаемые значения.",
	"validate": "Проверить структуру YAML, зависимости, выражения и тесты.",
	"coverage": "Покрытие активных формул проверяемым пакетом.",
	"missing":  "Формулы активного набора, отсутствующие в проверяемом пакете.",
	"explain":  "Вычислить формулу id с входами values и показать значения зависимостей.",
	"compare":  "Сравнить yaml (по умолчанию активный пакет) с другим пакетом other.",
	"export":   "Выгрузить активные формулы YAML.",
}

func addRuleTools(server *mcp.Server) {
	no := false
	for name, description := range ruleTools {
		tool := &mcp.Tool{Name: "pob_rules_" + name, Description: description + " Без записи на диск. Передавайте содержимое YAML без путей.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}}
		mcp.AddTool(server, tool, func(_ context.Context, _ *mcp.CallToolRequest, in rules.Request) (*mcp.CallToolResult, rules.Response, error) {
			out, err := rules.Query(name, in)
			return nil, out, err
		})
	}
}
