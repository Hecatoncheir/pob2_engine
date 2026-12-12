// Package files содержит архивный набор только для тестов сериализации и сессий.
package files

import "embed"

//go:embed *.json
var Fixture embed.FS
