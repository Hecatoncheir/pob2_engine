-- Снимок именно загруженной группы. Урон чужой группы не заменяет
-- отсутствующее действие. Проверку соответствия выполняет catalog.py.
dofile("/checks/loader.lua")
local json = require("dkjson")
local function read(name)
 local f = assert(io.open("/sample/"..name))
 local text = f:read("*a")
 f:close()
 return text
end

local function effects(env, group)
 local result = {}
 for _, skill in ipairs(env.player.activeSkillList) do
  if skill.socketGroup == group then
   for _, effect in ipairs(skill.effectList) do
    result[effect.grantedEffect.id] = true
   end
  end
 end
 return result
end

-- Ману тратит персонаж при установке, а не снаряд тотема.
-- Оставляем ту же группу, уровень и набор поддержек для обоих действий.
local function placementCost(xml)
 if not xml:find('mainActiveSkill="2"', 1, true) then return end
 local placement = xml:gsub('mainActiveSkill="2"', 'mainActiveSkill="1"', 1)
 loadBuildFromXML(placement, "placement")
 runCallback("OnFrame")
 local tab = build.calcsTab
 local id = tab.mainEnv.player.mainSkill.activeEffect.grantedEffect.id
 if id == "DarkEffigyPlayer" or id == "FlameEffigyPlayer" then
  return tab.mainOutput.ManaCost
 end
end

local function capture(i)
 local xml = read("case"..i..".xml")
 local placement = placementCost(xml)
 loadBuildFromXML(xml, "case"..i)
 runCallback("OnFrame")
 local tab = build.calcsTab
 local env, output = tab.mainEnv, tab.mainOutput
 local group = build.skillsTab.socketGroupList[1]
 local main = env.player.mainSkill.activeEffect
 local gems, sources = {}, {}
 for _, gem in ipairs(group.gemList) do
  local info = gem.gemData or {}
  table.insert(gems, {info.gameId or "", info.variantId or "", gem.level})
 end
 for _, entry in ipairs(output.SkillDPS or {}) do
  table.insert(sources, {entry.name or "", entry.dps or 0, entry.count or 1})
 end
 local pet = output.Minion or {}
 return {
  gems = gems, effects = effects(env, group), main = main.grantedEffect.id,
  part = main.statSet and main.statSet.index, sources = sources,
  FullDPS = output.FullDPS, SkillDPS = output.TotalDPS, AverageDamage = output.AverageDamage,
  ManaCost = placement or output.ManaCost, Rate = output.Speed, HitSpeed = output.HitSpeed or 0, TriggerRate = output.SkillTriggerRate,
  MinionHit = pet.AverageDamage, MinionRate = pet.Speed, MinionDPS = pet.TotalDPS,
 }
end

local first = tonumber(os.getenv("CASE_START")) or 0
local limit = tonumber(os.getenv("CASE_END")) or tonumber(read("count"))
for i = first, limit - 1 do
 local ok, fields = pcall(capture, i)
 if not ok then fields = {error = tostring(fields)} end
 print("CATALOG", i, json.encode(fields))
end
