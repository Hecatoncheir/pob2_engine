package engine

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

var attributeNames = map[string]int{
	"str": 0, "strength": 0, "сила": 0,
	"dex": 1, "dexterity": 1, "ловкость": 1,
	"int": 2, "intelligence": 2, "интеллект": 2,
}

func (e equipment) requires() [3]int {
	req := e.definition.Requires
	for i, n := range e.attributes {
		req[i] = max(req[i], n)
	}
	return req
}

func (c *Calculator) checkSlot(ctx context.Context, m build.Model, slot string, e equipment) error {
	if e.runes.invalid != "" {
		return fmt.Errorf("%s", e.runes.invalid)
	}
	if e.name == "" || !slices.Contains(e.allowed, slot) {
		return fmt.Errorf("проверьте название, базу и слот предмета %s", slot)
	}
	if err := c.checkPair(m, slot, e); err != nil {
		return err
	}
	if m.Level < e.level {
		return fmt.Errorf("требуется уровень %d, сейчас %d", e.level, m.Level)
	}
	if e.requires() == [3]int{} {
		return ctx.Err()
	}
	return c.checkAttributes(ctx, m, slot, e.requires())
}

func (c *Calculator) checkAttributes(ctx context.Context, m build.Model, slot string, required [3]int) error {
	m.Slots = maps.Clone(m.Slots)
	delete(m.Slots, slot)
	for set := 1; set <= 2; set++ {
		if !slotVisible(slot, set) {
			continue
		}
		m.WeaponSet = set
		r, err := c.calculateModel(ctx, m, calculation.Result{Stats: map[string]float64{}})
		if err != nil {
			return err
		}
		if err := requirements(r.Stats, required, set); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func requirements(stats map[string]float64, required [3]int, set int) error {
	names := []string{"силы", "ловкости", "интеллекта"}
	for i, key := range []string{"Str", "Dex", "Int"} {
		required[i] = int(math.Floor(float64(required[i]) * max(0, 1+stats["AttributeRequirementsPct"]/100)))
		if stats[key] < float64(required[i]) {
			return fmt.Errorf("набор %d требует %d %s, доступно %g", set, required[i], names[i], stats[key])
		}
	}
	return nil
}

func (c *Calculator) checkPreview(ctx context.Context, d *build.Document, slot string, e *equipment) bool {
	if slot == "" {
		return true
	}
	m, err := d.Model()
	if err == nil {
		err = c.checkSlot(ctx, m, slot, *e)
	}
	if err == nil {
		return true
	}
	e.lines = append(e.lines, row{"text": strings.TrimSpace(err.Error()), "size": 14})
	return false
}

// Проверка применяется симметрично при замене каждой из рук. Пустую
// вторую руку разрешаем, чтобы набор можно было собрать по частям.
func (c *Calculator) checkPair(m build.Model, slot string, e equipment) error {
	if !strings.HasPrefix(slot, "Weapon ") {
		return nil
	}
	m.WeaponSet = 1
	if strings.HasSuffix(slot, " Swap") {
		m.WeaponSet = 2
	}
	main, other := e, c.held(m, "Weapon 2")
	if strings.HasPrefix(slot, "Weapon 2") {
		main, other = c.held(m, "Weapon 1"), e
	}
	if main.name == "" || other.name == "" {
		return nil
	}
	bow := main.categoryIs("/Bows/", "bows", "луки")
	quiver := other.categoryIs("/Quivers/", "quivers", "колчаны")
	if bow != quiver {
		return fmt.Errorf("набор %d — лук допускает только колчан, а колчан требует лук", m.WeaponSet)
	}
	if !bow && main.categoryIs("/TwoHandWeapons/", "crossbows", "самострелы", "арбалеты", "staves", "посохи", "quarterstaves", "боевые посохи", "two hand maces", "двуручные булавы") {
		return fmt.Errorf("набор %d — для двуручной базы нужна свободная вторая рука. Особые исключения пока не поддерживаются", m.WeaponSet)
	}
	return nil
}

// Импортированный документ может обойти проверки редактора. Исключаем
// несовместимую вторую руку из расчёта всех групп, сохраняя исходный документ.
func (c *Calculator) validHands(m build.Model, r *calculation.Result) build.Model {
	slot := "Weapon 2"
	if m.WeaponSet == 2 {
		slot += " Swap"
	}
	if m.Slots[slot] <= 0 {
		return m
	}
	other := c.held(m, "Weapon 2")
	if err := c.checkPair(m, slot, other); err != nil {
		warn(r, fmt.Sprintf("item.%d.%s", m.Slots[slot], slot), err.Error()+". Предмет во второй руке не учтён.")
		m.Slots = maps.Clone(m.Slots)
		delete(m.Slots, slot)
	}
	return m
}
