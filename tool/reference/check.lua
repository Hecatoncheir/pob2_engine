-- LuaJIT не понимает служебную первую строку файлов среды PoB.
function loadfile(path)
 local f,err=io.open(path,"rb")
 if not f then return nil,err end
 local source=f:read("*a")
 f:close()
 return loadstring((source:gsub("^#[^\n]*","")),"@"..path)
end
function dofile(path)
 return assert(loadfile(path))()
end
dofile("HeadlessWrapper.lua")
newBuild()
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

for i=0,tonumber(read("count"))-1 do
 loadBuildFromXML(read("case"..i..".xml"),"case"..i)
 runCallback("OnFrame")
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
 local spirit=output.Spirit
 if spirit==1 and not db:Override(nil,"Spirit") and db:Sum("BASE",nil,"Spirit")==0
    and db:Sum("BASE",nil,"ExtraSpirit")==0 and db:Sum("BASE",nil,"SpiritTotal")==0 then
  spirit=0
 end
 local recent=db:GetCondition("HitRecently") and 1 or 0
 print(table.concat({"SCOPE",i,spirit,recent,output.HitSpeed or 0,build.calcsTab.mainEnv.enemyLevel},"\t"))
 action("ACTION",i,output)
 local extra=io.open("/sample/extra"..i..".xml","rb")
 if extra then
  local xml=extra:read("*a")
  extra:close()
  loadBuildFromXML(xml,"extra"..i)
  runCallback("OnFrame")
  action("EXTRA",i,build.calcsTab.mainOutput)
 end
end
