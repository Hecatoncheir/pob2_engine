package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type characterInput struct {
	Class, Ascendancy string
	Level             uint32
	Equipment         []struct{ Slot, Raw string }
	Passives          []int
	Skills, Items     []json.RawMessage
}

func (c *Calculator) GenerateCharacter(ctx context.Context, raw json.RawMessage) (string, error) {
	var in characterInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", err
	}
	if len(in.Skills)+len(in.Items) > 0 {
		return "", fmt.Errorf("списки skills и items в этом формате не поддерживаются. Для предметов используйте текстовые записи equipment")
	}
	index := slices.IndexFunc(c.classes, func(v native.Class) bool { return strings.EqualFold(in.Class, v.Name) })
	if index < 0 {
		return "", fmt.Errorf("укажите базовый класс персонажа из дерева GGG")
	}
	d, err := c.characterTree(ctx, in, c.classes[index])
	if err != nil {
		return "", err
	}
	for _, item := range in.Equipment {
		if strings.TrimSpace(item.Raw) == "" {
			return "", fmt.Errorf("для импорта предмета требуется его текст из игры")
		}
		d, err = c.equip(ctx, d, build.EquipmentEdit{Slot: item.Slot, Raw: item.Raw})
		if err != nil {
			return "", err
		}
	}
	out, err := d.Export()
	return string(out), err
}

func (c *Calculator) characterTree(ctx context.Context, in characterInput, class native.Class) (*build.Document, error) {
	id := uint32(class.ID)
	xml, err := c.GenerateBuild(ctx, &id, in.Level)
	if err != nil {
		return nil, err
	}
	d, err := build.Parse([]byte(xml))
	if err != nil {
		return nil, err
	}
	if in.Ascendancy != "" && !strings.EqualFold(in.Ascendancy, "None") {
		d, err = c.importAscendancy(ctx, d, class, in.Ascendancy)
		if err != nil {
			return nil, err
		}
	}
	if len(in.Passives) == 0 {
		return d, nil
	}
	return c.importPassives(d, in.Passives)
}

func (c *Calculator) importAscendancy(ctx context.Context, d *build.Document, class native.Class, name string) (*build.Document, error) {
	index := slices.IndexFunc(class.Ascensions, func(s string) bool { return strings.EqualFold(s, name) })
	if index < 0 {
		return nil, fmt.Errorf("у класса %s нет восхождения %s", class.Name, name)
	}
	change, err := c.ResolveTreeClass(ctx, d, build.TreeClassEdit{ClassID: class.ID, AscendancyID: index + 1})
	if err != nil {
		return nil, err
	}
	return d.WithResolvedTreeClass(change)
}

func (c *Calculator) importPassives(d *build.Document, ids []int) (*build.Document, error) {
	m, err := d.Model()
	if err != nil {
		return nil, err
	}
	change := build.PassiveChange{}
	for _, id := range ids {
		if slices.Contains(m.Nodes, id) {
			continue
		}
		change.Added = append(change.Added, id)
		change.Allocations = append(change.Allocations, build.PassiveAllocationChange{NodeID: id, After: build.AllocationCommon})
	}
	if len(change.Added) == 0 {
		return d, nil
	}
	m.Nodes = append(m.Nodes, change.Added...)
	if _, invalid := c.connected(m); len(invalid) > 0 {
		return nil, fmt.Errorf("проверьте недоступные или отсоединённые пассивы %v", invalid)
	}
	return d.WithResolvedTreeEdit(change)
}
