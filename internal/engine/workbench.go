package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

type WorkbenchError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *WorkbenchError) Error() string { return e.Code + ": " + e.Message }

type WorkbenchResult struct {
	Revision int             `json:"revision"`
	Result   json.RawMessage `json:"result"`
}

// Доступ сериализован в workbench.Service. Публикуем копию после проверки отчёта.
type Workbench struct {
	*Calculator
	doc      *build.Document
	name     string
	revision int
	power    *build.TreePower
	mode     build.TreeAllocationMode
	job      int
}

func NewWorkbench(ctx context.Context) (*Workbench, error) {
	c, err := New()
	if err != nil {
		return nil, err
	}
	return &Workbench{Calculator: c, name: "Новая сборка"}, ctx.Err()
}
func (w *Workbench) Close()       { w.Calculator = nil; w.doc = nil }
func (w *Workbench) Closed() bool { return w.Calculator == nil }

func num(a row, key string) int {
	switch v := a[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	}
	return 0
}
func str(a row, key string) string { s, _ := a[key].(string); return s }

func (w *Workbench) Call(ctx context.Context, method string, a row) (WorkbenchResult, error) {
	if revision, ok := a["expectedRevision"]; ok && num(row{"r": revision}, "r") != w.revision {
		return WorkbenchResult{}, &WorkbenchError{"STALE_REVISION", "Сборка изменилась, повторите просмотр"}
	}
	if err := ctx.Err(); err != nil {
		return WorkbenchResult{}, err
	}
	v, err := w.execute(ctx, method, a)
	if err != nil {
		return WorkbenchResult{}, err
	}
	raw, err := json.Marshal(v)
	return WorkbenchResult{Revision: w.revision, Result: raw}, err
}

func (w *Workbench) execute(ctx context.Context, method string, a row) (any, error) {
	switch method {
	case "getCatalog":
		return w.OriginalCatalog(ctx, str(a, "kind"), str(a, "query"), num(a, "offset"), num(a, "limit"))
	case "getGemIconAssets":
		return gemImages(ctx, a)
	case "getTreeIconAssets":
		return row{"icons": []row{}, "source": source}, nil
	case "getGemTooltip":
		return w.gemTip(a)
	case "createBuild", "loadBuild", "importCharacter":
		return w.open(ctx, method, a)
	}
	if w.doc == nil {
		return nil, &WorkbenchError{"NO_BUILD", "Откройте или создайте сборку"}
	}
	switch method {
	case "exportBuild":
		xml, err := w.doc.Export()
		return row{"xml": string(xml)}, err
	case "getBuildReport":
		return w.ReadBuildReport(ctx, w.doc, w.name)
	case "getBuildImageData":
		return w.imageData(ctx, a)
	case "getNodePower":
		return w.powerRequest(ctx, a)
	case "getTreeGeometry":
		return w.tree(ctx)
	case "getTreeHover":
		tip, err := w.ReadTreeNodeTooltip(ctx, w.doc, uint32(num(a, "id")), a["compare"] == true, false, w.mode)
		return row{"tooltip": tip}, err
	case "getNodeTooltip":
		return w.ReadTreeNodeTooltip(ctx, w.doc, uint32(num(a, "id")), a["compare"] == true, false, w.mode)
	case "inspectItem", "compareItem":
		return w.details(ctx, a, method == "compareItem")
	case "getCompatibleSupports", "previewSupport", "compareSupports":
		return w.supports(ctx, method, a)
	case "analyzeMarket", "compareMarket":
		return w.market(ctx, method, a)
	case "getTradeCatalog", "buildTradeSearch":
		return w.trade(method, a)
	}
	updated, err := w.edit(ctx, method, a)
	if err != nil {
		return nil, err
	}
	return w.commit(ctx, updated, w.name)
}

func (w *Workbench) open(ctx context.Context, method string, a row) (any, error) {
	xml := str(a, "xml")
	var err error
	switch method {
	case "createBuild":
		var id *uint32
		if _, ok := a["classId"]; ok {
			v := uint32(num(a, "classId"))
			id = &v
		}
		xml, err = w.GenerateBuild(ctx, id, uint32(max(1, num(a, "level"))))
	case "importCharacter":
		data, _ := json.Marshal(a["character"])
		if a["preview"] == true {
			return w.PreviewCharacter(ctx, data)
		}
		xml, err = w.GenerateCharacter(ctx, data)
	}
	if err != nil {
		return nil, err
	}
	doc, err := build.Parse([]byte(xml))
	if err != nil {
		return nil, err
	}
	name := str(a, "name")
	if name == "" {
		name = "Сборка"
	}
	result, err := w.commit(ctx, doc, name)
	if err == nil {
		w.mode = build.AllocationCommon
	}
	return result, err
}

func (w *Workbench) commit(ctx context.Context, d *build.Document, name string) (any, error) {
	report, err := w.ReadBuildReport(ctx, d, name)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if w.mode == build.AllocationWeaponSet3 {
		m, err := d.Model()
		if err != nil {
			return nil, err
		}
		if !m.HasThirdWeaponSet() {
			w.mode = build.AllocationCommon
		}
	}
	w.doc, w.name = d, name
	w.revision++
	w.power = nil
	return row{"report": report, "revision": w.revision}, nil
}

func (w *Workbench) details(ctx context.Context, a row, compare bool) (any, error) {
	raw, err := w.ReadEquipmentDetails(ctx, w.doc, build.EquipmentDetailsQuery{Slot: str(a, "slot"), Raw: str(a, "raw"), ItemID: uint32(num(a, "itemId")), Compare: compare})
	if err != nil {
		return nil, err
	}
	var v row
	if err = json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	if r, ok := v["comparison"].(row); ok {
		r["revision"] = w.revision
	}
	return v, nil
}

func (w *Workbench) edit(ctx context.Context, method string, a row) (*build.Document, error) {
	switch method {
	case "equipItem", "addItem":
		change := build.EquipmentEdit{Slot: str(a, "slot"), Raw: str(a, "raw"), ItemID: num(a, "itemId")}
		if method == "addItem" && change.Slot == "" {
			return w.doc.WithInventoryItem(change.Raw)
		}
		return w.equip(ctx, w.doc, change)
	case "selectWeaponSet":
		return w.doc.Edited(build.Edit{Selection: &build.SelectionEdit{WeaponSet: num(a, "index")}}, w.data)
	case "selectMainSkill":
		return w.selectSkill(ctx, a)
	case "treeAction":
		return w.treeEdit(ctx, a)
	case "treeOptions":
		return w.treeOptions(ctx, a)
	case "addSkillGroup", "updateSkillGroup", "deleteSkillGroup":
		return w.ResolveSkillGroup(ctx, w.doc, groupEdit(a, method == "deleteSkillGroup"))
	case "setConfig":
		values, _ := a["values"].(row)
		return w.config(values)
	case "setCustomMods":
		return w.config(row{"customMods": str(a, "text")})
	}
	return nil, &WorkbenchError{"UNSUPPORTED", "Для этой операции пока нет данных в локальном каталоге GGG"}
}

func (w *Workbench) config(values row) (*build.Document, error) {
	d := w.doc
	for _, k := range slices.Sorted(maps.Keys(values)) {
		v := values[k]
		item := &build.ConfigValue{Type: "string", Value: fmt.Sprint(v)}
		switch v.(type) {
		case bool:
			item.Type = "boolean"
		case float64:
			item.Type = "number"
		case nil:
			item = nil
		}
		next, err := d.Edited(build.Edit{Config: &build.ConfigEdit{Name: k, Value: item}}, w.data)
		if err != nil {
			return nil, err
		}
		d = next
	}
	return d, nil
}

func (w *Workbench) treeEdit(ctx context.Context, a row) (*build.Document, error) {
	id, action := num(a, "id"), str(a, "action")
	m, err := w.doc.Model()
	if err != nil {
		return nil, err
	}
	attr := map[int]build.PassiveAttribute{1: build.Strength, 2: build.Dexterity, 3: build.Intelligence}[num(a, "attribute")]
	exists := slices.Contains(m.Nodes, id)
	if action == "toggle" {
		action = "allocate"
		if exists {
			action = "refund"
		}
	}
	if attr != "" && (action == "right" || action == "allocate" && exists) {
		action = "set_attribute"
	}
	change, err := w.ResolveTreeEdit(ctx, w.doc, build.TreeNodeEdit{Action: action, NodeID: id, Attribute: attr, AllocationMode: w.mode})
	if err != nil {
		return nil, err
	}
	return w.doc.WithResolvedTreeEdit(change)
}

func (w *Workbench) treeOptions(ctx context.Context, a row) (*build.Document, error) {
	if id := num(a, "spec"); id > 0 {
		return w.selectSpec(ctx, id)
	}
	if a["class"] == nil && a["ascendancy"] == nil {
		if a["mode"] == nil {
			return nil, fmt.Errorf("укажите класс, восхождение или режим")
		}
		return w.setAllocationMode(num(a, "mode"))
	}
	mode := ""
	if a["reset"] == true {
		mode = "reset"
	}
	change, err := w.ResolveTreeClass(ctx, w.doc, build.TreeClassEdit{ClassID: num(a, "class"), AscendancyID: num(a, "ascendancy"), Mode: mode})
	if err != nil {
		return nil, err
	}
	return w.doc.WithResolvedTreeClass(change)
}

func (w *Workbench) setAllocationMode(index int) (*build.Document, error) {
	modes := []build.TreeAllocationMode{build.AllocationCommon, build.AllocationWeaponSet1, build.AllocationWeaponSet2, build.AllocationWeaponSet3}
	if index < 0 || index >= len(modes) {
		return nil, fmt.Errorf("неверный режим распределения")
	}
	if modes[index] == build.AllocationWeaponSet3 {
		m, err := w.doc.Model()
		if err != nil {
			return nil, err
		}
		connected, _ := w.connected(m)
		if !connected.HasThirdWeaponSet() {
			return nil, fmt.Errorf("третий набор требует узел 50042")
		}
	}
	w.mode = modes[index]
	return w.doc, nil
}

func (w *Workbench) tree(ctx context.Context) (row, error) {
	tree, err := w.ReadTreeGeometry(ctx, w.doc, false)
	if err != nil {
		return nil, err
	}
	nodes := []row{}
	edges := [][2]int{}
	for _, n := range tree.Nodes {
		node := row{"id": n.ID, "x": n.X, "y": n.Y, "name": n.Name, "type": n.Kind, "icon": n.Icon, "isAttribute": n.Attribute, "allocated": n.Allocated, "allocMode": n.AllocationMode, "drawSize": n.DrawSize, "disconnected": n.Disconnected}
		if n.Portrait != "" {
			node["portrait"] = n.Portrait
			node["preview"] = n.Preview
		}
		if n.SourceID != 0 {
			node["sourceId"] = n.SourceID
		}
		if n.Background != "" {
			node["background"] = n.Background
		}
		nodes = append(nodes, node)
	}
	for _, edge := range tree.Edges {
		edges = append(edges, [2]int{edge.FromNode, edge.ToNode})
	}
	return row{"version": tree.Version, "nodes": nodes, "edges": edges}, nil
}

func (w *Workbench) imageData(ctx context.Context, a row) (row, error) {
	r, err := w.ReadBuildReport(ctx, w.doc, w.name)
	if err != nil {
		return nil, err
	}
	data := row{"report": r}
	switch str(a, "view") {
	case "tree":
		data["tree"], err = w.ReadTreeGeometry(ctx, w.doc, false)
	case "node":
		data["tooltip"], err = w.ReadTreeNodeTooltip(ctx, w.doc, uint32(num(a, "id")), false, false, w.mode)
	}
	return data, err
}

func (w *Workbench) selectSpec(ctx context.Context, id int) (*build.Document, error) {
	m, err := w.doc.Model()
	if err != nil {
		return nil, err
	}
	m.ActiveSets.Tree = id
	d, err := w.doc.Edited(build.Edit{Selection: &build.SelectionEdit{Sets: &m.ActiveSets}}, w.data)
	if err != nil {
		return nil, err
	}
	identity, err := w.ResolveTreeSpec(ctx, d)
	if err != nil {
		return nil, err
	}
	return d.WithTreeIdentity(identity)
}
