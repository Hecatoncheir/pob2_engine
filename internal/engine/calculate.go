package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func (c *Calculator) GenerateBuild(ctx context.Context, id *uint32, level uint32) (string, error) {
	if level < 1 || level > 100 {
		return "", fmt.Errorf("уровень должен быть от 1 до 100")
	}
	classID := c.classes[0].ID
	if id != nil {
		classID = int(*id)
	}
	class, err := c.class(classID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`<PathOfBuilding2><Build level="%d" className="%s" ascendClassName="None" mainSocketGroup="1"/><Tree activeSpec="1"><Spec classId="%d" ascendClassId="0" treeVersion="1.0.0" nodes="%d"/></Tree><Skills activeSkillSet="1"><SkillSet id="1"/></Skills><Items activeItemSet="1"><ItemSet id="1"/></Items><Config activeConfigSet="1"><ConfigSet id="1"/></Config><Notes/></PathOfBuilding2>`, level, class.Name, class.ID, class.Start), ctx.Err()
}

func (c *Calculator) GenerateCharacter(ctx context.Context, raw json.RawMessage) (string, error) {
	var input struct {
		Class                   string
		Level                   uint32
		Equipment               []struct{ Slot, Raw string }
		Skills, Passives, Items json.RawMessage
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		return "", err
	}
	if len(input.Skills)+len(input.Passives)+len(input.Items) > 0 {
		return "", fmt.Errorf("пока поддерживаются только базовый класс, уровень и текстовые предметы в equipment")
	}
	index := slices.IndexFunc(c.classes, func(v native.Class) bool { return strings.EqualFold(input.Class, v.Name) })
	if index < 0 {
		return "", fmt.Errorf("укажите базовый класс персонажа из дерева GGG")
	}
	id := uint32(c.classes[index].ID)
	xml, err := c.GenerateBuild(ctx, &id, input.Level)
	if err != nil {
		return "", err
	}
	d, err := build.Parse([]byte(xml))
	if err != nil {
		return "", err
	}
	for _, it := range input.Equipment {
		if strings.TrimSpace(it.Raw) == "" {
			return "", fmt.Errorf("для импорта предмета требуется его текст из игры")
		}
		d, err = c.equip(ctx, d, build.EquipmentEdit{Slot: it.Slot, Raw: it.Raw})
		if err != nil {
			return "", err
		}
	}
	out, err := d.Export()
	return string(out), err
}

func (c *Calculator) equip(ctx context.Context, d *build.Document, change build.EquipmentEdit) (*build.Document, error) {
	updated, err := d.Edited(build.Edit{Equipment: &change}, c.data)
	if err != nil {
		return nil, err
	}
	return updated, c.ValidateEquipment(ctx, updated, change.Slot)
}

func (c *Calculator) Compare(ctx context.Context, a, b *build.Document) (calculation.Comparison, error) {
	return calculation.Compare(ctx, c, a, b)
}
func warn(r *calculation.Result, path, message string) {
	r.Issues = append(r.Issues, build.Issue{Code: "partial", Path: path, Message: message})
}
func messages(issues []build.Issue) []string {
	out := []string{}
	for _, v := range issues {
		out = append(out, v.Message)
	}
	return out
}

func (c *Calculator) Calculate(ctx context.Context, d *build.Document) (calculation.Result, error) {
	r := calculation.Result{Modifiers: []calculation.Modifier{}, DataID: dataID, DataSHA256: c.hash, Mode: source, Status: "partial", Stats: map[string]float64{}}
	m, err := d.Model()
	if err != nil {
		return r, err
	}
	r.InputSHA256, err = d.InputSHA256()
	if err != nil {
		return r, err
	}
	return c.calculateModel(ctx, m, r)
}

func (c *Calculator) calculateModel(ctx context.Context, m build.Model, r calculation.Result) (calculation.Result, error) {
	r.Issues = slices.Clone(m.Issues)
	warn(&r, "build", "Частичный расчёт. Учитываются характеристики, базовая защита и распознанные свойства. Особые механики восхождений, качество камней и полный DPS пока не рассчитаны.")
	if len(c.Gems) == 0 {
		warn(&r, "catalog", "Для справочника камней и баз предметов подключите локальный client-data.json.")
	}
	c.addGear(m, &r)
	customValues(m, &r)
	nodes, choices := activeNodes(m)
	s := r.Stats
	base := native.Base{Attributes: native.Attributes{Strength: s["Str"], Dexterity: s["Dex"], Intelligence: s["Int"]}, Armour: s["Armour"], Evasion: s["Evasion"], EnergyShield: s["EnergyShield"]}
	tree, err := native.Allocated(m.Class, m.AscendancyID, nodes, choices, base)
	if err != nil {
		return r, err
	}
	for _, line := range tree.Issues {
		warn(&r, "tree", line)
	}
	s["Str"], s["Dex"], s["Int"] = tree.Totals.Strength, tree.Totals.Dexterity, tree.Totals.Intelligence
	s["Armour"], s["Evasion"], s["EnergyShield"] = tree.Totals.Armour, tree.Totals.Evasion, tree.Totals.EnergyShield
	s["PassivePoints"] = float64(tree.Points)
	s["AscendancyPoints"] = float64(tree.AscendancyPoints)
	for key, value := range tree.Stats {
		if key != "choice" {
			s["tree."+key] = value
		}
	}
	c.addMainSkill(m, &r, tree.Stats)
	return r, ctx.Err()
}

func activeNodes(m build.Model) ([]int, map[int]string) {
	nodes := []int{}
	choices := map[int]string{}
	for _, id := range m.Nodes {
		key := strconv.Itoa(id)
		mode := m.PassiveAllocations[key]
		if mode == build.AllocationWeaponSet1 && m.WeaponSet != 1 || mode == build.AllocationWeaponSet2 && m.WeaponSet != 2 {
			continue
		}
		nodes = append(nodes, id)
		if attr := m.PassiveAttributes[key]; attr != "" {
			choices[id] = string(attr)
		}
	}
	return nodes, choices
}

func (c *Calculator) addGear(m build.Model, r *calculation.Result) {
	for _, key := range effects {
		if key != "All" {
			r.Stats[key] = 0
		}
	}
	equipped := c.equipped(m)
	for _, slot := range slices.Sorted(maps.Keys(equipped)) {
		c.applyItem(m, r, slot, equipped[slot])
	}
}

func slotVisible(slot string, weaponSet int) bool {
	if !strings.HasPrefix(slot, "Weapon ") {
		return true
	}
	return strings.HasSuffix(slot, " Swap") == (weaponSet == 2)
}

func (c *Calculator) equipped(m build.Model) map[string]int {
	equipped := maps.Clone(m.Slots)
	nodes, _ := activeNodes(m)
	for _, node := range nodes {
		if id := m.PassiveJewels[strconv.Itoa(node)]; id > 0 && c.sockets[node] {
			equipped[fmt.Sprint("Socket ", node)] = id
		}
	}
	for slot, id := range equipped {
		if id == 0 || !slotVisible(slot, m.WeaponSet) {
			delete(equipped, slot)
		}
	}
	return equipped
}

func (c *Calculator) applyItem(m build.Model, r *calculation.Result, slot string, id int) {
	it, err := findItem(m, id)
	if err != nil {
		return
	}
	e := c.parseItem(it.Raw)
	for key, v := range e.values {
		r.Stats[key] += v
	}
	if len(e.unknown) > 0 {
		warn(r, slot, fmt.Sprintf("%s — не учтено строк %d", e.name, len(e.unknown)))
	}
}

func (c *Calculator) addMainSkill(m build.Model, r *calculation.Result, tree map[string]float64) {
	if m.MainGroup < 1 || m.MainGroup > len(m.Groups) {
		return
	}
	group := m.Groups[m.MainGroup-1]
	if !group.Enabled || len(group.Gems) == 0 {
		return
	}
	skill := group.Gems[0]
	if !skill.Enabled {
		return
	}
	r.Skill = skill.Name
	i := slices.IndexFunc(c.Gems, func(g gem) bool { return g.ID == skill.ID && !g.Support })
	if i < 0 {
		warn(r, "skills", "Основного камня нет в локальном каталоге.")
		return
	}
	damage := c.Gems[i].Damage[skill.Level]
	if len(damage) != 3 {
		warn(r, "skills", "Для основного камня нет поддерживаемого диапазона базового урона.")
		return
	}
	c.addSpell(m, r, tree, group, damage)
}

func (c *Calculator) ResolveSkillGroup(ctx context.Context, d *build.Document, e build.SkillGroupEdit) (*build.Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	change := build.GemsEdit{GroupID: e.GroupID, Enabled: true, Delete: e.Delete}
	if e.GroupID > 0 {
		m, err := d.Model()
		if err != nil {
			return nil, err
		}
		if e.GroupID > len(m.Groups) {
			return nil, fmt.Errorf("группа не найдена")
		}
		old := m.Groups[e.GroupID-1]
		change.Label = old.Label
		change.Enabled = old.Enabled
	}
	if e.Label != nil {
		change.Label = *e.Label
	}
	for _, v := range e.Gems {
		change.Gems = append(change.Gems, build.GemInput{ID: v.ID, Level: v.Level, Quality: v.Quality, Enabled: v.Enabled == nil || *v.Enabled})
	}
	return d.Edited(build.Edit{Gems: &change}, c.data)
}

func (c *Calculator) NormalizeProgression(ctx context.Context, d *build.Document) (*build.Document, error) {
	_, err := c.Calculate(ctx, d)
	return d, err
}
