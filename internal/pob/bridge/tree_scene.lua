-- Источник pob-poe2-mcp, 312b337fa4a24f5ef55ebd38c8fd7bd46c7de78a, MIT.
local decimalPoint = tostring(0.5) == "0.5"
local numberArray = { __tojson = function(values)
    return "[" .. table.concat(values, ",") .. "]"
end }

-- Для полных числовых векторов достаточно того же tostring, что использует dkjson.
local function jsonVector(values, count)
    if not decimalPoint or #values ~= count then return values end
    for i = 1, count do
        local value = values[i]
        if type(value) ~= "number" or value ~= value or math.abs(value) == math.huge then return values end
    end
    return setmetatable(values, numberArray)
end

local function stringIndex(value, strings, indices)
    local index = indices[value]
    if index then return index end
    index = #strings + 1
    strings[index], indices[value] = value, index
    return index
end

local function appendNumbers(target, values)
    for i = 1, #values do target[#target + 1] = values[i] end
end

local function canPack(command)
    return getmetatable(command.positions) == numberArray
        and getmetatable(command.uv) == numberArray and getmetatable(command.color) == numberArray
        and type(command.blend) == "string" and type(command.index) == "number"
        and command.index >= 0 and command.index <= 4294967295 and command.index % 1 == 0
end

local function packTreeScene(scene)
    if not decimalPoint then return scene end
    local strings, indices, values = {}, {}, {}
    for _, command in ipairs(scene.commands) do
        if not canPack(command) then return scene end
        -- Порядок полей должен совпадать с treeDrawCommand в Go.
        values[#values + 1] = stringIndex(command.file, strings, indices)
        values[#values + 1] = stringIndex(command.blend, strings, indices)
        values[#values + 1] = command.index
        values[#values + 1] = command.clamp and 1 or 0
        appendNumbers(values, command.positions)
        appendNumbers(values, command.uv)
        appendNumbers(values, command.color)
    end
    scene.commands = nil
    scene.command_strings = strings
    scene.command_values = setmetatable(values, numberArray)
    return scene
end

local function texturePath(handle)
    if not handle then return "" end
    local file = assert(handle.sourcePath, "Путь текстуры не записан")
    assert(not file:match("^[/\\]") and not file:find(":", 1, true), "Недопустимый путь текстуры")
    for part in file:gmatch("[^/\\]+") do
        assert(part ~= "..", "Текстура находится вне каталога PoB")
    end
    return file
end
local function bounds(spec)
    local minX, maxX, minY, maxY = math.huge, -math.huge, math.huge, -math.huge
    for _, node in pairs(spec.nodes) do
        if node.type ~= "OnlyImage" and type(node.x) == "number" and type(node.y) == "number" then
            minX, maxX = math.min(minX, node.x), math.max(maxX, node.x)
            minY, maxY = math.min(minY, node.y), math.max(maxY, node.y)
        end
    end
    assert(minX < math.huge, "Нет узлов для отрисовки дерева")
    return minX, maxX, minY, maxY
end

local width, height = 1800, 1800

local function treeViewer(spec, power)
    local minX, maxX, minY, maxY = bounds(spec)
    local scale = math.min(
        (width - 100) / math.max(600, maxX - minX),
        (height - 100) / math.max(600, maxY - minY)
    )
    local viewer = construct("PassiveTreeView")
    viewer.showHeatMap = power == true
    viewer.AddNodeTooltip = function() end
    viewer.zoom = scale * spec.tree.size / math.min(width, height)
    viewer.zoomX, viewer.zoomY = -(minX + maxX) / 2 * scale, -(minY + maxY) / 2 * scale
    viewer.zoomLevel = math.log(viewer.zoom) / math.log(1.2)
    return viewer, scale
end

local function outsideViewport(positions)
    local left, top, right, bottom = math.huge, math.huge, -math.huge, -math.huge
    for i = 1, 8, 2 do
        left, right = math.min(left, positions[i]), math.max(right, positions[i])
        top, bottom = math.min(top, positions[i + 1]), math.max(bottom, positions[i + 1])
    end
    return right < 0 or bottom < 0 or left > width or top > height
end

local function clampsTexture(handle)
    for _, flag in ipairs(handle and handle.sourceFlags or {}) do
        if flag == "CLAMP" then return true end
    end
    return false
end

local function appendCommand(drawing, handle, positions, uv, index, mask)
    if outsideViewport(positions) then return end
    local clamp = clampsTexture(handle)
    local order = #drawing.commands + 1
    drawing.commands[order] = {
        file = texturePath(handle), clamp = clamp,
        positions = jsonVector(positions, 8), uv = jsonVector(uv, 8),
        index = index or 1, mask = mask, color = jsonVector({unpack(drawing.color)}, 4),
        layer = drawing.layer, subLayer = drawing.subLayer, order = order, blend = drawing.blend,
    }
end

local function textureArgs(extra, defaults)
    local count = #defaults
    if #extra < count then return defaults, extra[1], extra[2] end
    local coordinates = {}
    for i = 1, count do coordinates[i] = extra[i] end
    return coordinates, extra[count + 1], extra[count + 2]
end

local function rectangle(left, top, right, bottom)
    return {left, top, right, top, right, bottom, left, bottom}
end

local function drawColor(r, g, b, a)
    if type(r) == "string" then
        local hex = r:match("%x%x%x%x%x%x") or "FFFFFF"
        r = tonumber(hex:sub(1, 2), 16) / 255
        g = tonumber(hex:sub(3, 4), 16) / 255
        b = tonumber(hex:sub(5, 6), 16) / 255
    end
    return {r or 1, g or 1, b or 1, a or 1}
end

local function drawingHooks(commands, cursorPosition)
    local drawing = {commands = commands, color = {1, 1, 1, 1}, layer = 0, subLayer = 0, blend = "ALPHA"}
    return {
        SetDrawColor = function(...) drawing.color = drawColor(...) end,
        GetDrawColor = function() return unpack(drawing.color) end,
        SetDrawLayer = function(layer, subLayer)
            drawing.layer, drawing.subLayer = layer or drawing.layer, subLayer or 0
        end,
        GetDrawLayer = function() return drawing.layer, drawing.subLayer end,
        SetBlendMode = function(mode) drawing.blend = mode end,
        GetCursorPos = cursorPosition,
        IsKeyDown = function() return false end,
        GetTime = function() return 0 end,
        DrawString = function() end,
        DrawImage = function(handle, x, y, w, h, ...)
            local uv, index, mask = textureArgs({...}, {0, 0, 1, 1})
            appendCommand(drawing, handle, rectangle(x, y, x + w, y + h), rectangle(unpack(uv, 1, 4)), index, mask)
        end,
        DrawImageQuad = function(handle, x1, y1, x2, y2, x3, y3, x4, y4, ...)
            local uv, index, mask = textureArgs({...}, rectangle(0, 0, 1, 1))
            appendCommand(drawing, handle, {x1, y1, x2, y2, x3, y3, x4, y4}, uv, index, mask)
        end,
    }
end

local function connectsClassStarts(a, b)
    return (a == "ClassStart" and b == "AscendClassStart")
        or (a == "AscendClassStart" and b == "ClassStart")
end

local function visibleConnectors(spec)
    local connectors = {}
    for _, connector in pairs(spec.tree.connectors) do
        local a, b = spec.nodes[connector.nodeId1], spec.nodes[connector.nodeId2]
        if a and b and not connectsClassStarts(a.type, b.type) then
            connectors[#connectors + 1] = connector
        end
    end
    return connectors
end

local function recordTreeDraw(viewer, build, hooks)
    local tree = build.spec.tree
    local originalConnectors = tree.connectors
    tree.connectors = visibleConnectors(build.spec)
    local saved = {}
    for name, hook in pairs(hooks) do
        saved[name] = _G[name]
        _G[name] = hook
    end
    local ok, err = pcall(function()
        viewer:Draw(build, {x = 0, y = 0, width = width, height = height}, {})
    end)
    tree.connectors = originalConnectors
    for name in pairs(hooks) do _G[name] = saved[name] end
    assert(ok, err)
end

local function drawOrder(a, b)
    if a.layer ~= b.layer then return a.layer < b.layer end
    if a.subLayer ~= b.subLayer then return a.subLayer < b.subLayer end
    return a.order < b.order
end

-- Записывает штатную отрисовку без нативного окна PoB.
local function drawTreeScene(build, power, hoverID)
    local spec = build.spec
    local viewer, scale = treeViewer(spec, power)
    local commands = {}
    local hooks = drawingHooks(commands, function()
        local node = hoverID and spec.nodes[hoverID]
        if not node then return -10000, -10000 end
        return node.x * scale + viewer.zoomX + width / 2, node.y * scale + viewer.zoomY + height / 2
    end)
    recordTreeDraw(viewer, build, hooks)
    table.sort(commands, drawOrder)
    return {width = width, height = height, scale = scale, offsetX = viewer.zoomX + width / 2,
        offsetY = viewer.zoomY + height / 2, commands = commands}
end

return { draw = drawTreeScene, pack = packTreeScene }
