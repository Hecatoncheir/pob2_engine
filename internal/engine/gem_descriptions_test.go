package engine

import (
	"strings"
	"testing"
)

func TestPatchedGemDescriptionsDoNotReplaceClientData(t *testing.T) {
	for id := range translations27491293 {
		g := gem{ID: id, Description: "Original", DescriptionRu: "Исходное описание", Levels: []int{1}}
		w, _ := supportModel(t)
		w.Gems = []gem{g}
		shown := gemDescription(g)
		entry := w.gemEntries("skills")[0]
		if entry["descriptionRu"] != shown["ru"] || shown["text"] != g.Description || !strings.Contains(shown["ru"].(string), "Перевод PoB II") || w.Gems[0].DescriptionRu != g.DescriptionRu {
			t.Errorf("Не согласованы каталог, подсказка и исходные данные для %s", id)
		}
	}
	normal := gem{ID: frostboltID, Description: "Original", DescriptionRu: "Описание клиента"}
	if gemDescription(normal)["ru"] != normal.DescriptionRu {
		t.Error("Заменено неизменившееся описание")
	}
}
