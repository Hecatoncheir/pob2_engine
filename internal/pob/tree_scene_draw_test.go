package pob

import "testing"

func TestLuaTreeSceneRestoresDrawingAfterFailure(t *testing.T) {
	engine := localCalculator(t)
	library, _ := luaLibrary(engine.layout.Runtime, engine.layout.Native)
	const program = `
local scene = dofile("bridge/tree_scene.lua")
local originalImage = function() end
DrawImage = originalImage
local connectors = {}
local spec = { nodes = {{x = 0, y = 0}}, tree = {size = 600, connectors = connectors} }
construct = function()
    return { Draw = function()
        assert(DrawImage ~= originalImage and SetDrawColor ~= nil)
        assert(spec.tree.connectors ~= connectors)
        error("Ошибка отрисовки")
    end }
end
local function checkFailure(message)
    local ok, err = pcall(scene.draw, {spec = spec})
    assert(not ok and tostring(err):find(message, 1, true), tostring(err))
    assert(spec.tree.connectors == connectors, "Не восстановлены связи")
    assert(DrawImage == originalImage and SetDrawColor == nil, "Не восстановлены функции рисования")
end
checkFailure("Ошибка отрисовки")
connectors[1] = setmetatable({}, { __index = function() error("Ошибка чтения связи") end })
checkFailure("Ошибка чтения связи")
`
	if err := runLua(library, program); err != nil {
		t.Fatal(err)
	}
}
