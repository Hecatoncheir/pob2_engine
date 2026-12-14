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
end
