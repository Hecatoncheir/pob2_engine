-- Снимок разбора реальных строк дерева. Только текст и скалярные поля.
dofile("/checks/loader.lua")
local function clean(v)
 return (tostring(v or ""):gsub("[%c]", " "))
end
for line in io.lines("/sample/lines") do
 local mods, extra = modLib.parseMod(line)
 local status = not mods and "unknown" or (extra and "partial" or "parsed")
 local fields = {"RULE", clean(line), status, clean(extra)}
 for _,m in ipairs(mods or {}) do
  local t = m[1] or {}
  local spec = {m.name,m.type,type(m.value)=="number" and m.value or "",m.flags or 0,
    m.keywordFlags or 0,#m,t.type or "",t.var or "",t.neg and 1 or 0,modLib.formatMod(m)}
  for _,v in ipairs(spec) do
   table.insert(fields,clean(v))
  end
 end
 print(table.concat(fields,"\t"))
end
