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
	t := build.TreeGeometry{Version: "1.0.0"}
	m, err := d.Model()
	if err != nil {
		return t, err
	}
	positions, err := native.Overview(m.Class, m.AscendancyID)
	if err != nil {
		return t, err
	}
	for _, p := range positions {
		t.Nodes = append(t.Nodes, geometryNode(m, p))
		for _, next := range p.Edges {
			if p.ID < next {
				t.Edges = append(t.Edges, build.TreeGeometryEdge{FromNode: p.ID, ToNode: next})
			}
		}
	}
	return t, ctx.Err()
}
func geometryNode(m build.Model, p native.Position) build.TreeGeometryNode {
	mode := map[build.TreeAllocationMode]int{build.AllocationWeaponSet1: 1, build.AllocationWeaponSet2: 2}[m.PassiveAllocations[strconv.Itoa(p.ID)]]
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
	p, err := native.Inspect(m.Class, m.AscendancyID, int(id))
	if err != nil {
		return nil, err
	}
	t := &build.TreeNodeTooltip{NodeID: id}
	t.Lines = tooltipLines(p)
	if p.Preview {
		t.Lines = append(t.Lines, build.TreeTooltipLine{Size: 14, Text: "Для распределения очков выберите это восхождение."})
	}
	route, err := allocationRoute(m, p, mode)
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
	if compare && t.Points > 0 {
		t.Note = fmt.Sprintf("До узла — %d очк.", t.Points)
	}
	return t, ctx.Err()
}

func tooltipLines(p native.Position) []build.TreeTooltipLine {
	lines := []build.TreeTooltipLine{{Size: 20, Text: p.Name}}
	for _, line := range p.Lines {
		lines = append(lines, build.TreeTooltipLine{Size: 14, Text: line})
	}
	if p.Locked {
		lines = append(lines, build.TreeTooltipLine{Size: 14, Text: "Требуется особое условие разблокировки. Узел доступен для просмотра."})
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
		change.Allocations = append(change.Allocations, build.PassiveAllocationChange{NodeID: id, After: mode})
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
	return c.editPosition(ctx, m, e, class.Start, n)
}
func (c *Calculator) editPosition(ctx context.Context, m build.Model, e build.TreeNodeEdit, start int, n native.Position) (build.PassiveChange, error) {
	var change build.PassiveChange
	if n.Kind == "ClassStart" || n.Kind == "AscendClassStart" {
		return change, fmt.Errorf("недоступный узел %d", e.NodeID)
	}
	if n.Branch != "" || n.Kind == "Socket" {
		e.AllocationMode = build.AllocationCommon
	}
	change, err := c.changePath(m, e, start, n)
	if err != nil {
		return change, err
	}
	if e.Attribute != "" && e.Action != "refund" {
		if !n.Choice {
			return change, fmt.Errorf("для узла %d не предусмотрен выбор характеристики", n.ID)
		}
		change.Attributes = []build.PassiveAttributeChange{{NodeID: n.ID, Before: m.PassiveAttributes[strconv.Itoa(n.ID)], After: e.Attribute}}
	}
	return change, ctx.Err()
}

func (c *Calculator) changePath(m build.Model, e build.TreeNodeEdit, start int, n native.Position) (build.PassiveChange, error) {
	var empty build.PassiveChange
	exists := slices.Contains(m.Nodes, e.NodeID)
	if e.Action == "allocate" {
		if exists {
			return empty, fmt.Errorf("узел уже выбран")
		}
		return allocatePath(m, e, n)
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
	seen := map[int]bool{start: true}
	queue := []int{start}
	if id := c.ascendStart(m); id != 0 {
		seen[id] = true
		queue = append(queue, id)
	}
	for i := 0; i < len(queue); i++ {
		n, _ := c.data.Node(queue[i])
		for _, id := range n.Neighbors {
			if seen[id] || id == remove || !slices.Contains(m.Nodes, id) || !canContinue(m, queue[i], id) {
				continue
			}
			seen[id] = true
			queue = append(queue, id)
		}
	}
	return seen
}

func (c *Calculator) refund(m build.Model, start, remove int) build.PassiveChange {
	seen := c.reachable(m, start, remove)
	var change build.PassiveChange
	for _, id := range m.Nodes {
		if seen[id] {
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
	}
}
