package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func (c *Calculator) grantedSkills(m build.Model, r *calculation.Result, nodes []native.Node) {
	for _, node := range nodes {
		if len(node.Granted) > 0 {
			c.grantedChoice(m, r, node)
		}
	}
}

func (c *Calculator) grantedChoice(m build.Model, r *calculation.Result, node native.Node) {
	source := fmt.Sprintf("tree.%d.grants", node.Position)
	var names []string
	selected := 0
	for _, name := range node.Granted {
		g, ok := c.grantedGem(name)
		if !ok {
			warn(r, source, "Не удалось однозначно определить выданное умение «"+name+"» в каталоге клиента.")
			continue
		}
		entry := calculation.GrantedSkill{Position: node.Position, ID: g.ID, Name: g.Name, Choice: len(node.Granted) > 1}
		if g.RU != "" {
			entry.Name = g.RU
		}
		entry.Group = grantedGroup(m, g.ID)
		if entry.Group > 0 {
			selected++
		}
		names = append(names, entry.Name)
		r.Granted = append(r.Granted, entry)
	}
	if selected > 1 {
		warn(r, source, "Для этого узла можно выбрать только одно умение. Проверьте включённые группы.")
	}
	if selected == 0 && len(names) > 0 {
		diagnostic(r, "info", source, "Доступно через дерево вне включённых групп — "+strings.Join(names, ", ")+". Выдача сама по себе не добавляет применение в ротацию.")
	}
}

func grantedGroup(m build.Model, id string) int {
	for i, g := range m.Groups {
		if included(g, true) && g.Gems[0].ID == id {
			return i + 1
		}
	}
	return 0
}

func (c *Calculator) grantedGem(name string) (gem, bool) {
	// Если есть обычное и одноимённое умение восхождения, приоритет у восхождения.
	var common, asc []gem
	for _, g := range c.Gems {
		if g.Support || !strings.EqualFold(name, g.Name) || g.unavailable() {
			continue
		}
		if strings.Contains(g.ID, "/SkillGemAscendancy") {
			asc = append(asc, g)
		} else {
			common = append(common, g)
		}
	}
	if len(asc) == 1 {
		return asc[0], true
	}
	if len(asc) == 0 && len(common) == 1 {
		return common[0], true
	}
	return gem{}, false
}

// Умение предмета доступно для выбора, но само по себе не резервирует дух.
func grantFeastingBlade(m build.Model, r *calculation.Result, line, source string) bool {
	const id = "Metadata/Items/Gems/SkillGemBloodHarvestReservation"
	raw, ok := strings.CutPrefix(line, "Grants Skill: Level ")
	if !ok {
		return false
	}
	raw, ok = strings.CutSuffix(raw, " Feasting Blade")
	level, err := strconv.Atoi(raw)
	if !ok || err != nil || level < 1 || level > 40 {
		return false
	}
	r.Stats["FeastingBladeLevel"] = float64(level)
	if grantedGroup(m, id) == 0 {
		diagnostic(r, "info", source, fmt.Sprintf("Предмет даёт Feasting Blade уровня %d. Без включённой группы резерв и преобразование похищения не действуют.", level))
	} else {
		warn(r, source, "Feasting Blade включён. Накопление кровавой десятины вместо восстановления здоровья ещё не моделируется.")
	}
	return true
}
