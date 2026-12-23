package engine

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func (c *Calculator) ReadTreeGeometry(ctx context.Context, d *build.Document, _ bool) (build.TreeGeometry, error) {
	t := build.TreeGeometry{Version: native.CurrentVersion()}
	m, err := d.Model()
	if err != nil {
		return t, err
	}
	connected, detached := c.connected(m)
	positions, err := treeFlags(m).Overview(m.Class, m.AscendancyID, connected.Nodes, detached)
	if err != nil {
		return t, err
	}
	for _, p := range positions {
		node := geometryNode(m, p)
		if p.ID == 28254 && !p.Preview && !slices.Contains(detached, p.ID) {
			node.Allocated = true
		}
		node.Disconnected = slices.Contains(detached, p.ID)
		t.Nodes = append(t.Nodes, node)
		for _, next := range p.Edges {
			if p.ID < next {
				t.Edges = append(t.Edges, build.TreeGeometryEdge{FromNode: p.ID, ToNode: next})
			}
		}
	}
	return t, ctx.Err()
}

// Рисуем сохранённый выбор для обоих наборов оружия, даже если
// в расчёте сейчас участвует только один из них.
func attributeView(m build.Model, p native.Position) native.Position {
	if !p.Choice || p.Preview {
		return p
	}
	choice := m.PassiveAttributes[strconv.Itoa(p.ID)]
	switch choice {
	case build.Strength:
		p.Name = "Strength"
	case build.Dexterity:
		p.Name = "Dexterity"
	case build.Intelligence:
		p.Name = "Intelligence"
	default:
		return p
	}
	p.Icon = "Art/2DArt/SkillIcons/passives/plus" + string(choice) + ".png"
	p.Lines = slices.Clone(p.Lines)
	for i, line := range p.Lines {
		p.Lines[i] = strings.Replace(line, "any Attribute", p.Name, 1)
	}
	return p
}

func geometryNode(m build.Model, p native.Position) build.TreeGeometryNode {
	p = attributeView(m, p)
	mode := m.PassiveAllocations[strconv.Itoa(p.ID)].Weapon()
	size := 44.0
	if p.Kind != "Normal" {
		size = 70
	}
	return build.TreeGeometryNode{ID: p.ID, X: p.X, Y: p.Y, Name: p.Name, Kind: p.Kind, Icon: p.Icon,
		Portrait: p.Portrait, Preview: p.Preview, Background: p.Background, SourceID: p.SourceID,
		Allocated: !p.Preview && (p.Kind == "AscendClassStart" || slices.Contains(m.Nodes, p.ID)), Attribute: p.Choice, AllocationMode: mode, DrawSize: size}
}

func (c *Calculator) ReadTreeNodeTooltip(ctx context.Context, d *build.Document, id uint32, compare, _ bool, mode build.TreeAllocationMode) (*build.TreeNodeTooltip, error) {
	m, err := d.Model()
	if err != nil {
		return nil, err
	}
	p, err := inspectPosition(m, int(id))
	if err != nil {
		return nil, err
	}
	t := &build.TreeNodeTooltip{NodeID: id}
	t.Lines = tooltipLines(attributeView(m, p))
	if p.Preview {
		t.Lines = append(t.Lines, build.TreeTooltipLine{Size: 14, Text: "Для распределения очков выберите это восхождение."})
	}
	connected, detached := c.connected(m)
	if slices.Contains(detached, p.ID) {
		t.Lines = append(t.Lines, build.TreeTooltipLine{Size: 14, Text: "Узел недоступен или отсоединён. Бонус отключён. Верните очко и постройте путь заново."})
	}
	route, err := allocationRoute(connected, p, mode)
	if err != nil {
		t.Note = err.Error()
		return t, nil
	}
	if len(route.Nodes) > 0 {
		t.Origin = uint32(route.Origin)
	}
	slices.Reverse(route.Nodes)
	for _, v := range route.Nodes {
		t.Path = append(t.Path, uint32(v))
	}
	t.Points = uint32(route.Points)
	if compare && !p.Preview && len(route.Nodes) > 0 {
		c.comparePath(ctx, t, connected, routeMode(p, mode))
	}
	return t, ctx.Err()
}

func nodeDetails(p native.Position) []string {
	var result []string
	if p.BranchName != "" {
		result = append(result, "Восхождение · "+p.BranchName)
	}
	switch p.Kind {
	case "Keystone":
		result = append(result, "Ключевое пассивное умение")
	case "Notable", "AscendNotable":
		result = append(result, "Значимое пассивное умение")
	}
	if p.ParentName != "" {
		result = append(result, "Выберите один вариант узла «"+p.ParentName+"».")
	}
	if p.Free {
		result = append(result, "Выбор не расходует очко.")
	}
	if p.Locked {
		switch p.Branch {
		case "Duelist1":
			result = append(result, "Чтобы открыть позицию, сначала выберите отряд.")
		default:
			result = append(result, "Узел заблокирован в текущем дереве GGG. Доступен для просмотра.")
		}
	}
	return result
}

func tooltipLines(p native.Position) []build.TreeTooltipLine {
	lines := []build.TreeTooltipLine{{Size: 20, Text: p.Name}}
	for _, text := range nodeDetails(p) {
		lines = append(lines, build.TreeTooltipLine{Size: 14, Text: text})
	}
	for _, line := range p.Lines {
		lines = append(lines, build.TreeTooltipLine{Size: 14, Text: line})
	}
	if p.Kind == "Socket" {
		lines = append(lines, build.TreeTooltipLine{Size: 14, Text: "Гнездо для самоцвета"})
	}
	return lines
}

func allocatePath(m build.Model, e build.TreeNodeEdit, p native.Position) (build.PassiveChange, error) {
	var change build.PassiveChange
	route, err := allocationRoute(m, p, e.AllocationMode)
	if err != nil {
		return change, err
	}
	change.Added = route.Nodes
	mode := e.AllocationMode
	if mode == "" {
		mode = build.AllocationCommon
	}
	for _, id := range route.Nodes {
		after := mode
		if weaponMastery(p.ID) && id != p.ID {
			after = build.AllocationCommon
		}
		change.Allocations = append(change.Allocations, build.PassiveAllocationChange{NodeID: id, After: after})
	}
	return change, nil
}

func (c *Calculator) ResolveTreeEdit(ctx context.Context, d *build.Document, e build.TreeNodeEdit) (build.PassiveChange, error) {
	var change build.PassiveChange
	m, err := d.Model()
	if err != nil {
		return change, err
	}
	class, err := c.class(m.ClassID)
	if err != nil {
		return change, err
	}
	n, err := native.Lookup(m.Class, m.AscendancyID, e.NodeID)
	if err != nil {
		return change, err
	}
	if n.ID == 28254 && e.Action != "refund" {
		return change, fmt.Errorf("узел открывается автоматически после выбора всех трёх духов")
	}
	if questLocked(m, n) && e.Action != "refund" {
		return change, fmt.Errorf("ветвь узла %d не открыта в условиях персонажа", n.ID)
	}
	return c.editPosition(ctx, m, e, class.Start, n)
}
func (c *Calculator) editPosition(ctx context.Context, m build.Model, e build.TreeNodeEdit, start int, n native.Position) (build.PassiveChange, error) {
	var change build.PassiveChange
	if n.Kind == "ClassStart" || n.Kind == "AscendClassStart" {
		return change, fmt.Errorf("недоступный узел %d", e.NodeID)
	}
	mode, err := allocationMode(m, e, n)
	if err != nil {
		return change, err
	}
	e.AllocationMode = mode
	change, err = c.changePath(m, e, start, n)
	if err != nil {
		return change, err
	}
	if e.Attribute != "" && e.Action != "refund" {
		if !n.Choice {
			return change, fmt.Errorf("для узла %d не предусмотрен выбор характеристики", n.ID)
		}
		change.Attributes = []build.PassiveAttributeChange{{NodeID: n.ID, Before: m.PassiveAttributes[strconv.Itoa(n.ID)], After: e.Attribute}}
	}
	change.Points = c.previewPoints(m, change)
	return change, ctx.Err()
}

func allocationMode(m build.Model, e build.TreeNodeEdit, n native.Position) (build.TreeAllocationMode, error) {
	if weaponMastery(n.ID) && e.Action == "allocate" {
		if e.AllocationMode.Weapon() == 0 {
			e.AllocationMode = weaponMode(m.WeaponSet)
		}
		if hasMastery(m, e.AllocationMode.Weapon()) {
			return "", fmt.Errorf("набор уже имеет мастерство оружия")
		}
	} else if n.Branch != "" || n.Kind == "Socket" {
		e.AllocationMode = build.AllocationCommon
	}
	return e.AllocationMode, nil
}

func (c *Calculator) previewPoints(m build.Model, change build.PassiveChange) *build.PassivePointsChange {
	connected, _ := c.connected(m)
	points := build.PassivePointsChange{}
	for _, id := range connected.Nodes {
		spendPassive(&points.Before, m, id, m.PassiveAllocations[strconv.Itoa(id)])
	}
	for _, id := range connected.Nodes {
		if !slices.Contains(change.Removed, id) {
			spendPassive(&points.After, m, id, m.PassiveAllocations[strconv.Itoa(id)])
		}
	}
	for _, entry := range change.Allocations {
		if entry.After != "" {
			spendPassive(&points.After, m, entry.NodeID, entry.After)
		}
	}
	return &points
}

func spendPassive(points *build.PassivePoints, m build.Model, id int, mode build.TreeAllocationMode) {
	p, err := native.Lookup(m.Class, m.AscendancyID, id)
	if err != nil || p.Branch != "" || p.Kind == "ClassStart" || p.Free {
		return
	}
	switch mode {
	case build.AllocationWeaponSet1:
		points.WeaponSet1++
	case build.AllocationWeaponSet2:
		points.WeaponSet2++
	case build.AllocationWeaponSet3:
		points.WeaponSet3++
	default:
		points.Passives++
	}
}

func (c *Calculator) changePath(m build.Model, e build.TreeNodeEdit, start int, n native.Position) (build.PassiveChange, error) {
	var empty build.PassiveChange
	exists := slices.Contains(m.Nodes, e.NodeID)
	if e.Action == "allocate" {
		if exists {
			return empty, fmt.Errorf("узел уже выбран")
		}
		connected, detached := c.connected(m)
		if len(detached) != 0 {
			return empty, fmt.Errorf("сначала верните отсоединённые узлы %v", detached)
		}
		return allocatePath(connected, e, n)
	}
	if !exists {
		return empty, fmt.Errorf("узел не выбран")
	}
	switch e.Action {
	case "refund":
		return c.refund(m, start, e.NodeID), nil
	case "set_attribute":
		if e.Attribute == "" {
			return empty, fmt.Errorf("выберите характеристику")
		}
		return empty, nil
	default:
		return empty, fmt.Errorf("неизвестная операция дерева")
	}
}

// Снимаем и ту часть ветви, которая теряет связь с началом дерева.
func (c *Calculator) reachable(m build.Model, start, remove int) map[int]bool {
	allowed := eligibleNodes(m)
	delete(allowed, remove)
	// Условная позиция не может сама открывать путь к своим требованиям.
	pending := lockedDependencies(allowed)
	seen := c.reachableSet(m, start, allowed)
	for unlockNext(allowed, pending, seen) {
		seen = c.reachableSet(m, start, allowed)
	}
	return seen
}

func (c *Calculator) reachableSet(m build.Model, start int, allowed map[int]bool) map[int]bool {
	seen := map[int]bool{}
	// Сначала обходим восхождение. От него зависят третья ветка оружия,
	// дополнительные пути Оракула и вторая стартовая точка.
	if asc := c.ascendStart(m); asc != 0 {
		c.followPaths(m, []int{asc}, allowed, seen, false)
	}
	starts := []int{start}
	if seen[57253] || seen[12795] {
		if extra := pathSeekerStart(m); extra != 0 {
			starts = append(starts, extra)
		}
	}
	c.followPaths(m, starts, allowed, seen, seen[native.UnseenPath])
	return seen
}

func (c *Calculator) followPaths(m build.Model, queue []int, allowed, seen map[int]bool, oracle bool) {
	for _, id := range queue {
		seen[id] = true
	}
	for i := 0; i < len(queue); i++ {
		from := queue[i]
		neighbors := c.neighbors(m, from, oracle)
		if seen[native.EntwinedRealities] {
			neighbors = native.WithEntwinedNeighbors(from, oracle, neighbors)
		}
		for _, id := range neighbors {
			if !allowed[id] || seen[id] || !unlockedPath(m, seen, from, id) {
				continue
			}
			seen[id] = true
			queue = append(queue, id)
		}
	}
}

func unlockedPath(m build.Model, seen map[int]bool, from, id int) bool {
	if !seen[50042] && m.PassiveAllocations[strconv.Itoa(id)] == build.AllocationWeaponSet3 {
		return false
	}
	return canContinue(m, from, id)
}

func (c *Calculator) neighbors(m build.Model, id int, oracle bool) []int {
	if oracle {
		v, err := native.Lookup(m.Class, m.AscendancyID, id)
		if err == nil {
			return v.Edges
		}
	}
	n, _ := c.data.Node(id)
	return n.Neighbors
}

func (c *Calculator) refund(m build.Model, start, remove int) build.PassiveChange {
	beforeRemoval := c.reachable(m, start, 0)
	seen := c.reachable(m, start, remove)
	var change build.PassiveChange
	for _, id := range m.Nodes {
		if seen[id] || id != remove && !beforeRemoval[id] {
			continue
		}
		before := m.PassiveAllocations[strconv.Itoa(id)]
		if before == "" {
			before = build.AllocationCommon
		}
		change.Removed = append(change.Removed, id)
		change.Allocations = append(change.Allocations, build.PassiveAllocationChange{NodeID: id, Before: before})
	}
	return change
}

func (c *Calculator) ascendStart(m build.Model) int {
	class, err := c.class(m.ClassID)
	if err != nil || m.AscendancyID < 1 || m.AscendancyID > len(class.AscendStarts) {
		return 0
	}
	return class.AscendStarts[m.AscendancyID-1]
}

func (c *Calculator) identity(id, asc int) (build.TreeIdentity, error) {
	v, err := c.class(id)
	if err != nil {
		return build.TreeIdentity{}, err
	}
	if asc < 0 || asc > len(v.Ascensions) || (asc > 0 && v.Ascensions[asc-1] == "") {
		return build.TreeIdentity{}, fmt.Errorf("неизвестное восхождение")
	}
	name := "None"
	if asc > 0 {
		name = v.Ascensions[asc-1]
	}
	return build.TreeIdentity{Class: v.Name, Ascendancy: name}, nil
}

func (c *Calculator) ResolveTreeSpec(ctx context.Context, d *build.Document) (build.TreeIdentity, error) {
	m, err := d.Model()
	if err != nil {
		return build.TreeIdentity{}, err
	}
	return c.identity(m.ClassID, m.AscendancyID)
}

func (c *Calculator) ResolveTreeClass(ctx context.Context, d *build.Document, e build.TreeClassEdit) (build.TreeClassChange, error) {
	var result build.TreeClassChange
	m, err := d.Model()
	if err != nil {
		return result, err
	}
	if e.ClassID == 0 {
		e.ClassID = m.ClassID
	}
	result.Identity, err = c.identity(e.ClassID, e.AscendancyID)
	if err != nil {
		return result, err
	}
	return c.rebuildSpec(ctx, m, e, result)
}

func (c *Calculator) rebuildSpec(ctx context.Context, m build.Model, e build.TreeClassEdit, result build.TreeClassChange) (build.TreeClassChange, error) {
	class, _ := c.class(e.ClassID)
	nodes := []string{strconv.Itoa(class.Start)}
	if e.AscendancyID != 0 {
		nodes = append(nodes, strconv.Itoa(class.AscendStarts[e.AscendancyID-1]))
	}
	result.Attributes = map[string]string{}
	if e.Mode != "reset" && e.ClassID != m.ClassID && len(m.Nodes) > 1 {
		return result, fmt.Errorf("Смена класса требует соединения или сброса дерева")
	}
	if e.Mode != "reset" && e.ClassID == m.ClassID {
		nodes = preserveNodes(&result, m, e.AscendancyID, nodes)
	}
	id, asc := strconv.Itoa(e.ClassID), strconv.Itoa(e.AscendancyID)
	result.Spec = map[string]string{"classId": id, "ascendClassId": asc, "classInternalId": id, "ascendancyInternalId": asc, "secondaryAscendClassId": "0", "nodes": strings.Join(nodes, ","), "masteryEffects": ""}
	return result, ctx.Err()
}

func preserveNodes(result *build.TreeClassChange, m build.Model, asc int, nodes []string) []string {
	for _, id := range m.Nodes {
		v, err := native.Lookup(m.Class, asc, id)
		if err != nil || v.Kind == "ClassStart" || v.Kind == "AscendClassStart" {
			continue
		}
		key := strconv.Itoa(id)
		nodes = append(nodes, key)
		keepAllocation(result, m, key)
	}
	return nodes
}

func keepAllocation(result *build.TreeClassChange, m build.Model, key string) {
	appendID := func(s string) string { return strings.TrimPrefix(s+","+key, ",") }
	field := map[build.PassiveAttribute]string{build.Strength: "strNodes", build.Dexterity: "dexNodes", build.Intelligence: "intNodes"}[m.PassiveAttributes[key]]
	if field != "" {
		result.Attributes[field] = appendID(result.Attributes[field])
	}
	switch m.PassiveAllocations[key] {
	case build.AllocationWeaponSet1:
		result.WeaponOne = appendID(result.WeaponOne)
	case build.AllocationWeaponSet2:
		result.WeaponTwo = appendID(result.WeaponTwo)
	case build.AllocationWeaponSet3:
		result.WeaponThree = appendID(result.WeaponThree)
	}
}

func inspectPosition(m build.Model, id int) (native.Position, error) {
	p, err := native.Inspect(m.Class, m.AscendancyID, id)
	if err != nil {
		return p, err
	}
	if (questLocked(m, p) || slices.ContainsFunc(p.Requires, func(id int) bool { return !slices.Contains(m.Nodes, id) })) && !slices.Contains(m.Nodes, p.ID) {
		return p, fmt.Errorf("ветвь узла %d не открыта в условиях персонажа", id)
	}
	return p, nil
}
