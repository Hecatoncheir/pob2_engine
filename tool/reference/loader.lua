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
