dofile("/checks/loader.lua")
-- Ожидается загруженный HeadlessWrapper, рабочая папка PoB — src.
local function read(name)
 local f=assert(io.open("/sample/"..name))
 local text=f:read("*a")
 f:close()
 return text
end

-- Параметры одного действия для отдельного расчёта на конечном интервале.
local function action(kind,i,output)
 local row={kind,i}
 for _,key in ipairs({"Time","AverageDamage","ManaUnreserved","ManaRegen","ManaCost","Cooldown","TotalDot","IgniteDPS","HitSpeed","Duration"}) do
  table.insert(row,output[key] or 0)
 end
 local minion=output.Minion or {}
 table.insert(row,minion.Speed or 0)
 table.insert(row,minion.AverageDamage or 0)
 print(table.concat(row,"\t"))
end

-- В начале боя щит полон, только если он есть. Ёмкость берём
-- из самого PoB до сверки с движком.
local function openingResources(xml)
 if not xml:find('name="combatMode" string="opening"',1,true) then return end
 local config=build.configTab
 -- В режиме начала боя с неполным здоровьем эффект полной жизни выключен.
 config.input.conditionFullLife=not (xml:find('name="notFullLife" boolean="true"',1,true) or xml:find('name="lowLife" boolean="true"',1,true))
 if (build.calcsTab.mainOutput.EnergyShield or 0)>0 then
  config.input.conditionHaveEnergyShield=true
  config.input.conditionFullEnergyShield=true
 end
 config:BuildModList()
 build.buildFlag=true
 runCallback("OnFrame")
end

local function emit(kind,i,...)
 local fields={"POB",kind,i}
 for j=1,select("#",...) do
  local value=select(j,...)
  fields[#fields+1]=tostring(value or ""):gsub("[\t\n\r]"," ")
 end
 print(table.concat(fields,"\t"))
end
local function tree(i)
 local ids={}
 for _,node in pairs(build.spec.allocNodes) do
  ids[#ids+1]=node.id
  for index,desc in ipairs(node.sd or {}) do
   local m=node.mods and node.mods[index]
   if m and not m.isVariantName and desc~=" " and not node.allMasteryOptions then
    local status=m.extra and "extra" or not m.list and "unknown" or (m.combined and "joined" or (#m.list==0 and "empty" or "parsed"))
    if status~="parsed" then emit("tree",i,node.id,node.dn,index,status,desc) end
   end
  end
 end
 table.sort(ids)
 emit("ids",i,table.concat(ids,","))
end

for i=0,tonumber(read("count"))-1 do
 local xml=read("case"..i..".xml")
 loadBuildFromXML(xml,"case"..i)
 runCallback("OnFrame")
 openingResources(xml)
 local allocated={}
 for _,node in pairs(build.spec.allocNodes) do table.insert(allocated,node.id) end
 local row={"CASE",i,build.spec.curClassName,build.spec.curAscendClassName or "None",build.characterLevel,table.concat(allocated,",")}
 local output=build.calcsTab.mainOutput
 for _,key in ipairs({"Life","Mana","EnergyShield","Armour","Evasion","CritChance","Speed","AverageDamage","FullDPS"}) do
  table.insert(row,output[key] or "")
 end
 print(table.concat(row,"\t"))
 local more={"RESOURCES",i}
 for _,key in ipairs({"Str","Dex","Int","Spirit","FireResist","ColdResist","LightningResist","ChaosResist","TotalDPS"}) do
  table.insert(more,output[key] or "")
 end
 print(table.concat(more,"\t"))
 -- Сохраняем исходные поля выше без поправок. Изолируем технический
 -- минимум духа лишь при отсутствии всех источников и замены ресурса.
 local db=build.calcsTab.mainEnv.modDB
 print(table.concat({"STATE",i,output.EnergyShield or 0,db:GetCondition("HaveEnergyShield") and 1 or 0,db:GetCondition("FullEnergyShield") and 1 or 0},"\t"))
 local spirit=output.Spirit
 if spirit==1 and not db:Override(nil,"Spirit") and db:Sum("BASE",nil,"Spirit")==0
    and db:Sum("BASE",nil,"ExtraSpirit")==0 and db:Sum("BASE",nil,"SpiritTotal")==0 then
  spirit=0
 end
 local recent=db:GetCondition("HitRecently") and 1 or 0
 print(table.concat({"SCOPE",i,spirit,recent,output.HitSpeed or 0,build.calcsTab.mainEnv.enemyLevel},"\t"))
 action("ACTION",i,output)
 tree(i)
 emit("done",i)
 local extra=io.open("/sample/extra"..i..".xml","rb")
 if extra then
  local xml=extra:read("*a")
  extra:close()
  loadBuildFromXML(xml,"extra"..i)
  runCallback("OnFrame")
  action("EXTRA",i,build.calcsTab.mainOutput)
 end
end
