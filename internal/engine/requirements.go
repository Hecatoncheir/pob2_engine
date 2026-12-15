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
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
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
	if e.name == "" || !compatible(e, slot) {
		return fmt.Errorf("проверьте название, базу и слот предмета %s", slot)
	}
	if err := slotRestriction(m, slot, e); err != nil {
		return err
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
	return c.checkAttributes(ctx, m, slot, e)
}

func (c *Calculator) checkAttributes(ctx context.Context, m build.Model, slot string, item equipment) error {
	m.Slots = maps.Clone(m.Slots)
	delete(m.Slots, slot)
	for set := 1; set <= weaponSetCount(m); set++ {
		if !slotVisible(slot, set) {
			continue
		}
		m.WeaponSet = set
		r, err := c.calculateModel(ctx, m, calculation.Result{Stats: map[string]float64{}})
		if err != nil {
			return err
		}
		if slot == "Gloves" && r.Modifiers.Resolve("IgnoreGloveRequirements", nil).Known {
			continue
		}
		required := item.requires()
		applyMartialRequirements(item, &r)
		if err := requirements(r.Stats, required, set); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func applyMartialRequirements(item equipment, r *calculation.Result) {
	flags := native.Conditions{}
	setWeaponConditions(flags, item)
	if flags["meleeWeapon"] || flags["bow"] || flags["crossbow"] {
		r.Stats["AttributeRequirementsPct"] += r.Stats["MartialRequirementsPct"]
		if r.Modifiers.Resolve("GiantsBlood", nil).Known {
			r.Stats["AttributeRequirementsPct"] = (r.Stats["AttributeRequirementsPct"]+100)*3 - 100
		}
	}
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

func equippedFocus(m build.Model, e equipment) bool {
	if !e.categoryIs("/Focii/", "foci", "focuses", "фокусы") {
		return false
	}
	nodes, _ := activeNodes(m)
	return slices.Contains(nodes, 20701)
}

// Проверка применяется симметрично при замене каждой из рук. Пустую
// вторую руку разрешаем, чтобы набор можно было собрать по частям.
func (c *Calculator) checkPair(m build.Model, slot string, e equipment) error {
	if !strings.HasPrefix(slot, "Weapon ") {
		return nil
	}
	m.WeaponSet = slotSet(slot)
	main, other := e, c.held(m, "Weapon 2")
	if strings.HasPrefix(slot, "Weapon 2") {
		main, other = c.held(m, "Weapon 1"), e
	}
	if main.name == "" || other.name == "" {
		return nil
	}
	bow := main.categoryIs("/Bows/", "bows", "луки")
	quiver := other.categoryIs("/Quivers/", "quivers", "колчаны")
	early := earlyPassives(m)
	if bow && early.Resolve("WandBow", nil).Known && other.categoryIs("/Wands/", "wands", "жезлы") {
		return nil
	}
	if main.categoryIs("/Talismans/", "talismans", "талисманы") && other.categoryIs("/Sceptres/", "sceptres", "скипетры") && other.rarity != "UNIQUE" && other.rarity != "УНИКАЛЬНЫЙ" && early.Resolve("SceptreTalisman", nil).Known {
		return nil
	}
	if early.Resolve("GiantsBlood", nil).Known && !quiver && (strings.Contains(main.definition.ID, "/TwoHandMaces/") || strings.Contains(main.definition.ID, "/TwoHandAxes/") || strings.Contains(main.definition.ID, "/TwoHandSwords/")) {
		return nil
	}
	if bow != quiver {
		return fmt.Errorf("набор %d — лук допускает только колчан, а колчан требует лук", m.WeaponSet)
	}
	if main.categoryIs("/Staves/FourStaff", "staves", "посохи") && equippedFocus(m, other) {
		return nil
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
	slot += setSuffix(m.WeaponSet)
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

// Проверяем и при примерке, и при чтении готового документа. Ограничение
// действует даже у нагрудника без требований к характеристикам.
func slotRestriction(m build.Model, slot string, item equipment) error {
	if slotSet(slot) == 3 && !m.HasThirdWeaponSet() {
		return fmt.Errorf("третий набор требует узел 50042")
	}
	if slot == "Ring 3" {
		nodes, _ := activeNodes(m)
		if !slices.Contains(nodes, 34785) {
			return fmt.Errorf("для третьего кольца нужен дополнительный слот в дереве")
		}
	}

	if slot != "Body Armour" || item.rarity == "NORMAL" || item.rarity == "ОБЫЧНЫЙ" || item.rarity == "ОБЫЧНАЯ" {
		return nil
	}
	nodes, _ := activeNodes(m)
	if slices.Contains(nodes, 9988) {
		return fmt.Errorf("узел «Шедевр кузнеца» допускает только нагрудник обычной редкости")
	}
	return nil
}
