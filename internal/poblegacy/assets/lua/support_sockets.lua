local maxSupportGems = 5
local attribute = "pob2SupportSocketCount"

local function knownCount(value)
	if type(value) ~= "number" or value % 1 ~= 0 or value < 0 or value > maxSupportGems then return nil end
	return value
end

local function importedCount(sockets)
	local shape = getmetatable(sockets)
	if not shape or shape.__jsontype ~= "array" then return nil end
	for _, color in ipairs(sockets) do
		if color ~= "W" then return nil end
	end
	return knownCount(#sockets)
end

local function savedGroup(skillSet, attrib, index)
	if attrib.removed ~= "true" or not skillSet.removedSocketGroupList then return skillSet.socketGroupList[index] end
	-- PoB хранит снятые умения отдельно от активных групп.
	local key = (attrib.removedSource or "") .. "\0" .. (attrib.removedSlot or "") .. "\0" .. (attrib.removedSkillId or "")
	return skillSet.removedSocketGroupList[key]
end

local function loadSkill(original)
	return function(tab, node, skillSetId)
		original(tab, node, skillSetId)
		if node.elem ~= "Skill" then return end
		local skillSet = tab.skillSets[skillSetId]
		local group = savedGroup(skillSet, node.attrib, #skillSet.socketGroupList)
		for index, gem in ipairs(group.gemList) do
			gem.supportSocketCount = knownCount(tonumber(node[index].attrib[attribute]))
		end
	end
end

local function writeGroupCounts(groupNode, gems)
	for index, gemNode in ipairs(groupNode) do
		local count = gems[index].supportSocketCount
		if count ~= nil then
			gemNode.attrib[attribute] = tostring(count)
		end
	end
end

local function saveSkills(original)
	return function(tab, xml)
		original(tab, xml)
		for _, setNode in ipairs(xml) do
			local skillSet = tab.skillSets[tonumber(setNode.attrib.id)]
			for index, groupNode in ipairs(setNode) do
				local group = savedGroup(skillSet, groupNode.attrib, index)
				writeGroupCounts(groupNode, group.gemList)
			end
		end
	end
end

local function install(common)
	local class = common.classes and common.classes.SkillsTab
	if not class then return end
	class.LoadSkill = loadSkill(class.LoadSkill)
	class.Save = saveSkills(class.Save)
end

-- За один шаг импорта PoB добавляет одну группу для распознанного умения.
-- Сохраняем число гнёзд перед следующим шагом, пока PoB ещё не отсортировал группы.
local function importedSkillPairs(skills, groups, originalPairs)
	local nextSkill, state, first = originalPairs(skills)
	local groupCount = #groups
	local function advance(list, previousKey)
		if #groups > groupCount then
			groupCount = #groups
			local gem = groups[groupCount].gemList[1]
			gem.supportSocketCount = importedCount(skills[previousKey].gemSockets)
		end
		return nextSkill(list, previousKey)
	end
	return advance, state, first
end

local function importCharacter(build, character)
	local import = build.importTab.ImportItemsAndSkills
	local environment = getfenv(import)
	local function pairsForImport(values)
		if values == character.skills then
			return importedSkillPairs(values, build.skillsTab.socketGroupList, environment.pairs)
		end
		return environment.pairs(values)
	end
	setfenv(import, setmetatable({ pairs = pairsForImport }, { __index = environment, __newindex = environment }))
	local ok, problem = pcall(import, build.importTab, character)
	setfenv(import, environment)
	if not ok then error(problem, 0) end
end

return { maxSupportGems = maxSupportGems, install = install, importCharacter = importCharacter }
