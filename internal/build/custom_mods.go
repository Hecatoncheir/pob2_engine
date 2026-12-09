package build

import (
	"fmt"
	"unicode/utf8"
)

// Прежняя правка customMods управляет блоком Default. Именованные блоки
// остаются частью сборки, включая выключенные и блоки других наборов условий.
func editCustomModifierBlock(set, legacy *element, value *ConfigValue) error {
	if value != nil && (value.Type != "string" || !utf8.ValidString(value.Value) || len(value.Value) > 65536) {
		return fmt.Errorf("пользовательские модификаторы: до 65536 байт UTF-8")
	}
	if legacy != nil {
		set.remove(legacy)
	}
	for _, block := range set.children("CustomModifierBlock") {
		if block.attr("title", "Default") == "Default" {
			if value == nil {
				set.remove(block)
			} else {
				block.set("enabled", "true")
				block.parts = []part{{text: value.Value}}
			}
			return nil
		}
	}
	if value != nil {
		block := newElement("CustomModifierBlock")
		block.set("title", "Default")
		block.set("enabled", "true")
		block.parts = []part{{text: value.Value}}
		set.parts = append(set.parts, part{element: block})
	}
	return nil
}
