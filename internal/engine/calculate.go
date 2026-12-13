package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resistance"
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
	r := calculation.Result{DataID: dataID, DataSHA256: c.hash, Mode: source, Status: "partial", Stats: map[string]float64{}}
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
	kind := hitConditions(m, &r)
	element := c.addMainSkill(m, &r)
	nodes, choices := activeNodes(m)
	tree, err := native.Allocated(m.Class, m.AscendancyID, nodes, choices, r.Modifiers)
	if err != nil {
		return r, err
	}
	r.Modifiers = tree.Modifiers
	addCharacterStats(&r, tree)
	addResources(m, &r)
	addResistances(m, &r)
	if kind != "" && element != "" {
		estimateSpell(&r, kind, element)
	}
	return r, ctx.Err()
}

func addCharacterStats(r *calculation.Result, tree *native.Result) {
	s := r.Stats
	for _, line := range tree.Issues {
		warn(r, "tree", line)
	}
	s["Str"], s["Dex"], s["Int"] = tree.Totals.Strength, tree.Totals.Dexterity, tree.Totals.Intelligence
	addDefence(r, "Armour", tree.Totals.Armour)
	addDefence(r, "Evasion", tree.Totals.Evasion)
	addDefence(r, "EnergyShield", tree.Totals.EnergyShield)
	for _, key := range []string{"LifeBonus", "ManaBonus", "SpiritBonus"} {
		s[key] = r.Modifiers.Resolve(key, nil).Apply(0, modifier.Exact)
	}
	s["PassivePoints"] = float64(tree.Points)
	s["AscendancyPoints"] = float64(tree.AscendancyPoints)
	for key, value := range tree.Stats {
		s["tree."+key] = value
	}
}

func addResistances(m build.Model, r *calculation.Result) {
	level := 1
	if raw := m.Config["areaLevel"].Value; raw != "" {
		value, ok := parseNumber(raw)
		if !ok || math.Trunc(value) != value {
			warn(r, "config.areaLevel", "Для расчёта сопротивлений укажите целый уровень области от 1 до 100.")
			return
		}
		level = int(value)
	}
	stats, err := resistance.Calculate(level, &r.Modifiers)
	if err != nil {
		warn(r, "config.areaLevel", "Сопротивления не рассчитаны, "+err.Error()+".")
		return
	}
	maps.Copy(r.Stats, stats)
}

func addDefence(r *calculation.Result, stat string, value float64) {
	if value < 0 || math.IsInf(value, 0) || math.IsNaN(value) {
		warn(r, stat, "Недопустимый результат расчёта защиты. Проверьте свойства "+stat+".")
		return
	}
	r.Stats[stat] = value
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
	source := fmt.Sprintf("item.%d.%s", id, slot)
	it, err := findItem(m, id)
	if err != nil {
		warn(r, source, err.Error())
		return
	}
	e := c.parseItem(it.Raw)
	for _, mod := range e.mods {
		mod.Source = source + "." + mod.Source
		r.Modifiers = append(r.Modifiers, mod)
	}
	for _, line := range e.unknown {
		warn(r, source+"."+line.Source, fmt.Sprintf("%s — не учтено свойство «%s»", e.name, line.Line))
	}
}

func (c *Calculator) addMainSkill(m build.Model, r *calculation.Result) string {
	if m.MainGroup < 1 || m.MainGroup > len(m.Groups) {
		return ""
	}
	group := m.Groups[m.MainGroup-1]
	if !group.Enabled || len(group.Gems) == 0 {
		return ""
	}
	skill := group.Gems[0]
	if !skill.Enabled {
		return ""
	}
	r.Skill = skill.Name
	source := gemSource(m.MainGroup, 1, skill)
	warnQuality(r, skill, source)
	i := slices.IndexFunc(c.Gems, func(g gem) bool { return g.ID == skill.ID && !g.Support })
	if i < 0 {
		warn(r, source, "Основного камня нет в локальном каталоге.")
		return ""
	}
	damage := c.Gems[i].Damage[skill.Level]
	if len(damage) != 3 {
		warn(r, source, "Для основного камня нет поддерживаемого диапазона базового урона.")
		return ""
	}
	c.addSupports(r, m.MainGroup, group.Gems[1:])
	return addGemDamage(r, damage, source)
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
