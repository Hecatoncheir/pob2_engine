-- Каталог и совместимость используют данные и проверку исходного PoB.
return function(methods, fail, granted, canPreview, finish, supportSockets)
local assets
local gemTooltip
local function tooltipInstance(params)
	if params.groupId ~= nil or params.sourceIndex ~= nil then
		if params.id ~= nil or params.level ~= nil or params.quality ~= nil then fail("INVALID_REQUEST", "Укажите камень группы либо отдельный ID с уровнем и качеством") end
		local group = build.skillsTab.socketGroupList[params.groupId]
		local instance = group and granted.gems(build, group)[params.sourceIndex]
		if not instance or not instance.gemData then fail("INVALID_REQUEST", "Камень группы не найден") end
		local result = {}
		for key, value in pairs(instance) do result[key] = value end
		return result
	end
	local gem = build.data.gems[params.id]
	if not gem or not gem.grantedEffect then fail("INVALID_REQUEST", "Неизвестный ID камня") end
	return { gemData = gem, gemId = params.id, nameSpec = gem.name, skillId = gem.grantedEffectId,
		level = params.level or 1, quality = params.quality or 0, count = 1,
		enabled = true, enableGlobal1 = true, enableGlobal2 = true, corruptLevel = 0, corrupted = false }
end
function methods.getGemTooltip(params)
	local instance = tooltipInstance(params)
	local collector = { lines = {} }
	function collector:AddLine(size, text)
		if type(text) == "string" and text:match("%S") then
			text = text:gsub("^(%^x%x%x%x%x%x%x)%s+", "%1"):gsub("^%s+", "")
			self.lines[#self.lines + 1] = { size = size, text = text }
		end
	end
	function collector:AddSeparator()
		if #self.lines > 0 and not self.lines[#self.lines].separator then self.lines[#self.lines + 1] = { separator = true } end
	end
	gemTooltip = gemTooltip or LoadModule("Classes/GemTooltip")
	gemTooltip.AddGemTooltip(collector, build, instance)
	if collector.lines[#collector.lines] and collector.lines[#collector.lines].separator then table.remove(collector.lines) end
	return { source = "original-lua", lines = collector.lines }
end
local function iconAsset(gem)
	if not assets then
		assets = {}
		for file, coordinates in pairs(build.data.skillAssets.ddsCoords or {}) do
			if file:match("^gem%-icons_") then
				for name, index in pairs(coordinates) do
					assets[name] = { file = "Data/Skills/" .. file, index = index }
				end
			end
		end
	end
	return gem.grantedEffect and assets[gem.grantedEffect.icon]
end
function methods.getGemIconAssets(params)
	local result = {}
	for _, id in ipairs(params.ids or {}) do
		local gem = build.data.gems[id]
		if not gem then fail("INVALID_REQUEST", "Неизвестный ID камня") end
		local asset = iconAsset(gem)
		result[#result + 1] = asset and { id = id, file = asset.file, index = asset.index } or { id = id, error = "В исходном PoB нет иконки этого камня" }
	end
	return { icons = result }
end
local function legacyCompatibleSupports(group)
	for index, gem in ipairs(granted.gems(build, group)) do
		local support = gem.gemData and gem.gemData.grantedEffect.support
		if (index == 1 and support) or (index > 1 and not support) then
			fail("INVALID_REQUEST", "Сначала нужен камень умения, затем камни поддержки")
		end
	end
	local result = {}
	for id, gem in pairs(build.data.gems) do
		if gem.grantedEffect and gem.grantedEffect.support and granted.canSupport(group, gem.grantedEffect) then
			result[#result + 1] = id
		end
	end
	table.sort(result)
	return { source = "original-lua", supportIds = result }
end

local function matchingSkill(group, target, effectId)
	local first
	for index, skill in ipairs(group.displaySkillList or {}) do
		local effect = skill.activeEffect
		if effect.srcInstance == target and (not effectId or effect.grantedEffect.id == effectId) then
			if index == group.mainActiveSkill then return index end
			first = first or index
		end
	end
	return first
end

local function requireSkillIndex(group, target, effectId)
	if target and target.gemData and target.gemData.grantedEffect.support then
		fail("INVALID_REQUEST", "В выбранной позиции находится камень поддержки")
	end
	local index = group.enabled and target and target.enabled and matchingSkill(group, target, effectId)
	if not index then fail("INVALID_REQUEST", "Выбранное умение выключено или недоступно") end
	return index
end

local function existingSupports(gems)
	local existing, ids = {}, {}
	for _, gem in ipairs(gems) do
		local data = gem.gemData
		if data and data.grantedEffect.support and gem.gemId and not existing[data] then
			existing[data] = true
			ids[#ids + 1] = gem.gemId
		end
	end
	return existing, ids
end

local reasons = {
	UNKNOWN_SUPPORT_ID = "Камень с таким ID не найден в каталоге PoB",
	NOT_A_SUPPORT = "Указанный камень не является поддержкой",
	SUPPORTS_DISABLED = "Для этого умения нельзя добавлять поддержки",
	ALREADY_IN_GROUP = "Эта поддержка уже есть в группе или гнезде экипировки",
	INCOMPATIBLE_SKILL = "Поддержка не подходит выбранному умению по правилам PoB",
}

local function checkSupport(id, scope, skill, existing)
	local data = build.data.gems[id]
	local reason
	if not data then
		reason = "UNKNOWN_SUPPORT_ID"
	elseif not (data.grantedEffect and data.grantedEffect.support) then
		reason = "NOT_A_SUPPORT"
	elseif scope == "none" then
		reason = "SUPPORTS_DISABLED"
	elseif existing[data] then
		reason = "ALREADY_IN_GROUP"
	elseif not calcLib.canGrantedEffectSupportActiveSkill(data.grantedEffect, skill) then
		reason = "INCOMPATIBLE_SKILL"
	end
	return { supportId = id, compatible = reason == nil, reasonCode = reason, reason = reasons[reason] }
end

local function availableSupports(scope, skill, existing)
	local ids = {}
	if scope == "none" then return ids end
	for id, data in pairs(build.data.gems) do
		local effect = data.grantedEffect
		if effect and effect.support and not existing[data] and calcLib.canGrantedEffectSupportActiveSkill(effect, skill) then
			ids[#ids + 1] = id
		end
	end
	table.sort(ids)
	return ids
end

local function supportScope(group)
	return group.noSupports and "none" or granted.scope(build, group) or "group"
end

local function socketSummary(gems, scope, target)
	local count, enabled = 0, 0
	for _, gem in ipairs(gems) do
		if gem.gemData and gem.gemData.grantedEffect.support then
			count = count + 1
			if gem.enabled then enabled = enabled + 1 end
		end
	end
	local capacity = target.supportSocketCount
	return { supportCount = count, enabledSupportCount = enabled, scope = scope,
		supportsAllowed = scope ~= "none", maxSupportGems = supportSockets.maxSupportGems,
		capacity = capacity or require("dkjson").null, capacityStatus = capacity and "known" or "unavailable" }
end

function methods.getCompatibleSupports(params)
	local group = build.skillsTab.socketGroupList[params.groupId]
	if not group then fail("INVALID_REQUEST", "Группа не найдена") end
	if params.targetIndex == nil then return legacyCompatibleSupports(group) end
	local gems = granted.gems(build, group)
	local index = requireSkillIndex(group, gems[params.targetIndex])
	local skill = group.displaySkillList[index]
	local scope = supportScope(group)
	local existing, ids = existingSupports(gems)
	return { source = "original-lua", effectId = skill.activeEffect.grantedEffect.id, scope = scope,
		existingSupportIds = ids, supportIds = availableSupports(scope, skill, existing),
		sockets = socketSummary(gems, scope, gems[params.targetIndex]), warnings = methods.getBuildReport().warnings,
		candidate = params.supportId and checkSupport(params.supportId, scope, skill, existing) or nil }
end

if not canPreview then return end

function methods.measureSupportPreview(params)
	local group = build.skillsTab.socketGroupList[params.groupId]
	if not group or not group.enabled then fail("INVALID_REQUEST", "Группа умений выключена или недоступна") end
	if build.mainSocketGroup ~= params.groupId then
		methods.selectMainSkill({ control = "groups", id = params.groupId })
	end
	local target = granted.gems(build, group)[params.targetIndex]
	local index = requireSkillIndex(group, target, params.effectId)
	local expectedEffect = group.displaySkillList[index].activeEffect.grantedEffect.id
	if group.mainActiveSkill ~= index then
		methods.selectMainSkill({ control = "skills", id = index })
	end
	local skill = build.calcsTab.mainEnv.player.mainSkill
	local effect = skill.activeEffect
	if effect.srcInstance ~= target or effect.grantedEffect.id ~= expectedEffect then
		fail("CALCULATION_FAILED", "Lua выбрал другое умение")
	end

	if params.supportId then
		local gem = build.data.gems[params.supportId]
		local support = gem and gem.grantedEffect
		if not support or not support.support or not calcLib.canGrantedEffectSupportActiveSkill(support, skill) then
			fail("INVALID_REQUEST", "Эта поддержка не подходит выбранному умению")
		end
	end
	return { dps = methods.getSnapshot().output.TotalDPS, effectId = effect.grantedEffect.id,
		part = target.skillPart or 1, statSet = effect.statSet and effect.statSet.index or 1 }
end

local function compareWithBaseline(params, before)
	methods.updateSkillGroup({ groupId = params.groupId, gems = params.gems })
	local after = methods.measureSupportPreview({
		groupId = params.groupId, targetIndex = params.targetIndex, effectId = before.effectId,
	})
	if before.part ~= after.part or before.statSet ~= after.statSet then
		fail("CALCULATION_FAILED", "изменился вариант выбранного умения")
	end
	return { before = before.dps, after = after.dps, warnings = methods.getBuildReport().warnings }
end

local function compareSupport(params)
	return compareWithBaseline(params, methods.measureSupportPreview(params))
end

-- После каждой примерки возвращаем состав группы и выбор активного умения.
local function trySupportPreview(compare, ...)
	local skills = build.skillsTab
	local state = skills:CreateUndoState()
	local dirty = build.modFlag
	local ok, result = pcall(compare, ...)
	skills:RestoreUndoState(state)
	finish()
	build.modFlag = dirty
	return ok, result
end

function methods.previewSupport(params)
	local ok, result = trySupportPreview(compareSupport, params)
	if not ok then error(result, 0) end
	return result
end

local function withSupport(gems, id)
	local result = {}
	for index, gem in ipairs(gems) do
		result[index] = copyTable(gem, true)
		result[index].sourceIndex = index
	end
	result[#result + 1] = { id = id, level = 1, quality = 0, enabled = true }
	return result
end

local function compareCandidate(params, before, eligibility)
	local id = eligibility.supportId
	if not eligibility.compatible then
		return { supportId = id, error = { code = eligibility.reasonCode, message = eligibility.reason } }
	end
	local ok, result = trySupportPreview(compareWithBaseline, {
		groupId = params.groupId, targetIndex = params.targetIndex, gems = withSupport(params.gems, id),
	}, before)
	if not ok then
		local problem = type(result) == "table" and result or { code = "CALCULATION_FAILED", message = tostring(result) }
		return { supportId = id, error = { code = problem.code, message = problem.message } }
	end
	local delta = before.dps and result.after and result.after - before.dps
	return { supportId = id, after = result.after, delta = delta, warnings = result.warnings }
end

local function compareSupportBatch(params)
	local before = methods.measureSupportPreview(params)
	local group = build.skillsTab.socketGroupList[params.groupId]
	local skill = build.calcsTab.mainEnv.player.mainSkill
	local scope = supportScope(group)
	local existing = existingSupports(granted.gems(build, group))
	local candidates = {}
	for index, id in ipairs(params.supportIds) do
		candidates[index] = checkSupport(id, scope, skill, existing)
	end
	local results = {}
	for index, candidate in ipairs(candidates) do
		results[index] = compareCandidate(params, before, candidate)
	end
	return { source = "original-lua", effectId = before.effectId, before = before.dps, results = results }
end

function methods.compareSupports(params)
	local ok, result = trySupportPreview(compareSupportBatch, params)
	if not ok then error(result, 0) end
	return result
end
end
