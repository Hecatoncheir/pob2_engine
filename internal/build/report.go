package build

import "fmt"

func (d *Document) NotesText() string {
	notes, _ := d.root.child("Notes")
	if notes == nil {
		return ""
	}
	return notes.content()
}

func (d *Document) TreeTitles() []map[string]any {
	tree, _ := d.root.child("Tree")
	if tree == nil {
		return nil
	}
	var result []map[string]any
	for i, spec := range tree.children("Spec") {
		result = append(result, map[string]any{"id": i + 1, "title": spec.attr("title", "")})
	}
	return result
}

// WithInventoryItem добавляет предмет в список без смены экипировки.
func (d *Document) WithInventoryItem(raw string) (*Document, error) {
	if raw == "" {
		return nil, fmt.Errorf("пустой предмет")
	}
	copy, err := d.copyForEdit()
	if err != nil {
		return nil, err
	}
	items, _, err := copy.equipmentSet(true)
	if err != nil {
		return nil, err
	}
	_, err = newEquipmentItem(items, raw)
	return copy, err
}
