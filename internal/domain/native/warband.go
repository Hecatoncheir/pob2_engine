package native

import (
	"slices"
	"strings"
)

// У ветвей отрядов по четыре настоящих узла на месте общих заглушек.
// Все выделенные варианты должны принадлежать одному умению из узла 635.
var warbandGems = []string{
	"Metadata/Items/Gem/SkillGemAscendancyRedbladeForge",
	"Metadata/Items/Gems/SkillGemTempestOfTheMutewind",
	"Metadata/Items/Gems/SkillGemBrinerotConduit",
}

func warbandGem(v vertex) string {
	const prefix = "AscendancyDuelist1Style2Choice"
	if v.Branch != "Duelist1" || !strings.HasPrefix(v.ID, prefix) {
		return ""
	}
	choice, _, ok := strings.Cut(strings.TrimPrefix(v.ID, prefix), "Notable")
	if !ok || len(choice) != 1 || choice[0] < '1' || choice[0] > '3' {
		return ""
	}
	return warbandGems[choice[0]-'1']
}

func WarbandGem(id int) string {
	t, err := official()
	if err != nil {
		return ""
	}
	return warbandGem(t.Nodes[id])
}

// WarbandSkills перечисляет умения в порядке вариантов GGG.
func WarbandSkills() []string { return slices.Clone(warbandGems) }

// В мастерской доступны только узлы выбранного умения. В автономном
// поиске без групп умений сохраняется возможность сравнить отряды.
func (flags Conditions) SelectWarband(selected string) {
	for _, gem := range warbandGems {
		flags[gem] = gem == selected
	}
	flags["warbandSelected"] = selected != ""
}

func (flags Conditions) warbandVisible(v vertex) bool {
	if v.Locked {
		return !flags["warbandSelected"]
	}
	enabled, known := flags[warbandGem(v)]
	return !known || enabled
}
