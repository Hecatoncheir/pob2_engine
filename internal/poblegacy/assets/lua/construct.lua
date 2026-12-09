-- В PoB 0.24 конструктор вызывается после создания объекта.
return function(className, ...)
	if not common.classes[className] then LoadModule("Classes/" .. className) end
	if common.classes[className][className] then
		local object = new(className)
		return object[className](object, ...)
	end
	return new(className, ...)
end
