package engine

import (
	"context"
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func groupEdit(a row, remove bool) build.SkillGroupEdit {
	e := build.SkillGroupEdit{GroupID: num(a, "groupId"), Delete: remove}
	if label, ok := a["label"].(string); ok {
		e.Label = &label
	}
	gems, _ := a["gems"].([]any)
	for _, v := range gems {
		g, _ := v.(row)
		enabled := g["enabled"] != false
		e.Gems = append(e.Gems, build.SkillGroupGem{ID: str(g, "id"), Level: max(1, num(g, "level")), Quality: num(g, "quality"), Enabled: &enabled, SourceIndex: num(g, "sourceIndex")})
	}
	return e
}

func (w *Workbench) LoadSkillDraft(ctx context.Context, xml string, a row) (int, error) {
	doc, err := build.Parse([]byte(xml))
	if err != nil {
		return 0, err
	}
	edit := groupEdit(a, false)
	w.doc, err = w.ResolveSkillGroup(ctx, doc, edit)
	if err != nil {
		return 0, err
	}
	if edit.GroupID != 0 {
		return edit.GroupID, nil
	}
	m, err := w.doc.Model()
	return len(m.Groups), err
}

func (w *Workbench) gemTip(a row) (row, error) {
	id, level := str(a, "id"), max(1, num(a, "level"))
	if id == "" && w.doc != nil {
		m, err := w.doc.Model()
		if err != nil {
			return nil, err
		}
		group, pos := num(a, "groupId")-1, num(a, "sourceIndex")-1
		if group < 0 || group >= len(m.Groups) || pos < 0 || pos >= len(m.Groups[group].Gems) {
			return nil, fmt.Errorf("камень не найден")
		}
		g := m.Groups[group].Gems[pos]
		id, level = g.ID, g.Level
	}
	return w.describeGem(id, level)
}

func gemDescription(g gem) row {
	if g.Description == "" {
		return row{"text": "В этой версии клиента нет описания камня.", "size": 14}
	}
	return row{"text": g.Description, "ru": g.DescriptionRu, "size": 14}
}

func damageLabel(kind any) string {
	switch kind {
	case "fire":
		return "Урон огнём"
	case "cold":
		return "Урон холодом"
	case "physical":
		return "Физический урон"
	case "chaos":
		return "Урон хаосом"
	case "lightning":
		return "Урон молнией"
	default:
		return "Базовый урон"
	}
}

func (w *Workbench) describeGem(id string, level int) (row, error) {
	for _, g := range w.Gems {
		if id != g.ID {
			continue
		}
		lines := []row{{"text": g.Name, "size": 20}, {"text": fmt.Sprintf("Уровень %d", level), "size": 14}}
		lines = append(lines, gemDescription(g))
		if line := reservationLine(g, level); line != "" {
			lines = append(lines, row{"text": line, "size": 14})
		}
		if g.CastSpeed != 0 {
			lines = append(lines, row{"text": fmt.Sprintf("Скорость сотворения чар %+g%%", g.CastSpeed), "size": 14})
		}
		if d := g.Damage[level]; len(d) == 3 {
			lines = append(lines, row{"text": fmt.Sprintf("%s %v–%v", damageLabel(d[0]), d[1], d[2]), "size": 14})
		}
		return row{"source": source, "name": g.Name, "ru": g.RU, "lines": lines}, nil
	}
	return nil, fmt.Errorf("камня нет в локальном каталоге")
}

func (c *Calculator) ResolveSkillChoice(ctx context.Context, d *build.Document, e build.SkillChoiceEdit) (build.SkillChoiceChange, error) {
	m, err := d.Model()
	if err != nil {
		return build.SkillChoiceChange{}, err
	}
	change := build.SkillChoiceChange{Group: m.MainGroup}
	switch e.Control {
	case "groups":
		change.Group = e.OptionID
	case "skills":
		change.ActiveSkill = e.OptionID
	default:
		return change, fmt.Errorf("в каталоге нет вариантов действия для этого умения")
	}
	if change.Group < 1 || change.Group > len(m.Groups) {
		return change, fmt.Errorf("нет такой группы")
	}
	if e.Control == "skills" && e.OptionID != 1 {
		return change, fmt.Errorf("доступно только основное умение")
	}
	return change, ctx.Err()
}

func (c *Calculator) ValidateSkillChoice(ctx context.Context, d *build.Document, e build.SkillChoiceEdit) error {
	_, err := c.ResolveSkillChoice(ctx, d, e)
	return err
}
func (w *Workbench) selectSkill(ctx context.Context, a row) (*build.Document, error) {
	e := build.SkillChoiceEdit{Control: str(a, "control"), OptionID: num(a, "id")}
	change, err := w.ResolveSkillChoice(ctx, w.doc, e)
	if err != nil {
		return nil, err
	}
	return w.doc.WithResolvedSkillChoice(e, change)
}
