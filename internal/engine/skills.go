package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/gamedata"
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
	id, level, quality := str(a, "id"), max(1, num(a, "level")), num(a, "quality")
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
		id, level, quality = g.ID, g.Level, g.Quality
	}
	return w.describeGem(id, level, quality)
}

func gemDescription(g gem) row {
	if g.Description == "" {
		return row{"text": "В этой версии клиента нет описания камня.", "size": 14}
	}
	return row{"text": g.Description, "ru": g.russianDescription(), "size": 14}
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

func (w *Workbench) describeGem(id string, level, quality int) (row, error) {
	for _, g := range w.Gems {
		if id != g.ID {
			continue
		}
		lines := gemLines(g, level)
		lines = append(lines, gemPreview(g, level, quality)...)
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
	if e.GroupAttribute() != "" && e.Control != "rotation_priority" {
		if _, ok := clientmeta.Summon(primaryGem(m).ID); !ok {
			return change, fmt.Errorf("основное умение не призывает поддерживаемых приспешников")
		}
		if e.OptionID < 0 || e.OptionID > 100 {
			return change, fmt.Errorf("укажите значение от 1 до 100 или 0 для общей настройки")
		}
		return change, ctx.Err()
	}
	switch e.Control {
	case "rotation_priority":
		if e.OptionID < 0 || e.OptionID > 100 {
			return change, fmt.Errorf("приоритет должен быть от 0 до 100")
		}
	case "groups":
		change.Group = e.OptionID
	case "stat_sets":
		return chooseVariant(m, e.OptionID)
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

func primaryGem(m build.Model) build.Gem {
	if m.MainGroup < 1 || m.MainGroup > len(m.Groups) {
		return build.Gem{}
	}
	gems := m.Groups[m.MainGroup-1].Gems
	if len(gems) == 0 {
		return build.Gem{}
	}
	return gems[0]
}

func chooseVariant(m build.Model, option int) (build.SkillChoiceChange, error) {
	skill := primaryGem(m)
	if attacks := clientmeta.Attacks(skill.ID); len(attacks) > 0 {
		if option < 1 || option > len(attacks) || attacks[option-1].Damage[skill.Level] <= 0 {
			return build.SkillChoiceChange{}, fmt.Errorf("удар недоступен на этом уровне")
		}
		return build.SkillChoiceChange{Group: m.MainGroup, Gem: 1, Effect: skill.ID}, nil
	}
	variants := clientmeta.Variants(skill.ID)
	if len(variants) == 0 || (option != 1 && len(variants[option].Damage[skill.Level]) != 3) {
		return build.SkillChoiceChange{}, fmt.Errorf("вариант умения недоступен на этом уровне")
	}
	return build.SkillChoiceChange{Group: m.MainGroup, Gem: 1, Effect: skill.ID}, nil
}

func addVariants(info row, skill build.Gem) {
	if attacks := clientmeta.Attacks(skill.ID); len(attacks) > 0 {
		entries := []row{}
		for i, a := range attacks {
			entries = append(entries, row{"id": i + 1, "label": a.Label, "effect": a.Effect})
		}
		info["statSets"] = row{"enabled": true, "selected": max(1, skill.StatSet), "entries": entries}
		return
	}
	entries := []row{{"id": 1, "label": "Основное попадание"}}
	variants := clientmeta.Variants(skill.ID)
	if v, ok := variants[1]; ok {
		entries[0] = row{"id": 1, "label": v.Label, "effect": v.Effect}
	}
	for _, id := range slices.Sorted(maps.Keys(variants)) {
		v := variants[id]
		if id != 1 && len(v.Damage[skill.Level]) == 3 {
			entries = append(entries, row{"id": id, "label": v.Label, "effect": v.Effect})
		}
	}
	if len(entries) > 1 || skill.StatSet > 1 {
		info["statSets"] = row{"enabled": len(entries) > 1, "selected": max(1, skill.StatSet), "entries": entries}
	}
}

func (c *Calculator) ValidateSkillChoice(ctx context.Context, d *build.Document, e build.SkillChoiceEdit) error {
	_, err := c.ResolveSkillChoice(ctx, d, e)
	return err
}
func (w *Workbench) selectSkill(ctx context.Context, a row) (*build.Document, error) {
	e := build.SkillChoiceEdit{Control: str(a, "control"), OptionID: num(a, "id")}
	if e.Control == "statSets" {
		e.Control = "stat_sets"
	}
	change, err := w.ResolveSkillChoice(ctx, w.doc, e)
	if err != nil {
		return nil, err
	}
	return w.doc.WithResolvedSkillChoice(e, change)
}

func gemLines(g gem, level int) []row {
	lines := []row{{"text": g.Name, "size": 20}, {"text": fmt.Sprintf("Уровень %d", level), "size": 14}}
	if reason := gamedata.UnobtainableReason(g.ID); reason != "" {
		lines = append(lines, row{"text": reason, "size": 14})
	}
	lines = append(lines, gemDescription(g))
	lines = append(lines, skillDetails(g.ID, level)...)
	if line := reservationLine(g, level); line != "" {
		lines = append(lines, row{"text": line, "size": 14})
	}
	if s := clientmeta.CastSeconds(g.ID); s > 0 {
		lines = append(lines, row{"text": fmt.Sprintf("Базовое время применения %g с", s), "size": 14})
	}
	for _, line := range append(supportLines(g.ID, level), ongoingLines(g.ID, level)...) {
		lines = append(lines, row{"text": line, "size": 14})
	}
	if d := g.Damage[level]; len(d) == 3 {
		lines = append(lines, row{"text": fmt.Sprintf("%s %v–%v", damageLabel(d[0]), d[1], d[2]), "size": 14})
	}
	return lines
}
