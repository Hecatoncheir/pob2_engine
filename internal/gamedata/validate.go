package gamedata

import (
	"fmt"
	"slices"
)

func (d *Dataset) validate() error {
	if len(d.catalog.Classes) == 0 || len(d.catalog.Gems) == 0 || len(d.catalog.Items) == 0 || len(d.catalog.Nodes) == 0 {
		return fmt.Errorf("неполный каталог")
	}
	if err := d.validateClasses(); err != nil {
		return err
	}
	if err := d.validateGems(); err != nil {
		return err
	}
	if err := d.validateItems(); err != nil {
		return err
	}
	if err := d.validateNodes(); err != nil {
		return err
	}
	return validateConstants(d.catalog.Constants)
}

func validateConstants(c Constants) error {
	if !finite(c.ResistanceFloor) || c.ResistanceFloor < -1000 || c.ResistanceFloor > 0 {
		return fmt.Errorf("неверная нижняя граница сопротивлений")
	}
	for _, v := range []float64{c.LifePerLevel, c.ManaPerLevel, c.MaxResistance, c.CritBonus, c.ManaRegen} {
		if !finite(v) || v <= 0 {
			return fmt.Errorf("неверная числовая константа")
		}
	}
	if c.MaxResistance > 100 || c.ManaRegen > 1 {
		return fmt.Errorf("константа вне допустимого диапазона")
	}
	return nil
}

func (d *Dataset) validateClasses() error {
	ids, names := make(map[int]bool), make(map[string]bool)
	for _, c := range d.catalog.Classes {
		if c.ID < 1 || c.Name == "" || ids[c.ID] || names[c.Name] || c.Strength < 0 || c.Dexterity < 0 || c.Intelligence < 0 {
			return fmt.Errorf("неверный или повторный класс %d", c.ID)
		}
		ids[c.ID], names[c.Name] = true, true
		if _, ok := d.Node(c.StartNode); !ok {
			return fmt.Errorf("нет старта класса %s", c.Name)
		}
	}
	return nil
}

func (d *Dataset) validateGems() error {
	ids := make(map[string]bool)
	aliasOwners := make(map[string]string)
	for _, gem := range d.catalog.Gems {
		if ids[gem.ID] {
			return fmt.Errorf("повторный камень %s", gem.ID)
		}
		ids[gem.ID] = true
		if err := registerGemAliases(aliasOwners, gem); err != nil {
			return err
		}
		if err := validateGem(gem); err != nil {
			return err
		}
	}
	return nil
}

func registerGemAliases(owners map[string]string, gem Gem) error {
	for _, alias := range []string{gem.ID, gem.GameID, gem.VariantID, gem.SkillID, gem.Name} {
		owner, used := owners[alias]
		if alias == "" || (used && owner != gem.ID) {
			return fmt.Errorf("неверный или повторный камень %s", gem.ID)
		}
		owners[alias] = gem.ID
	}
	return nil
}

func validateGem(gem Gem) error {
	missingCastTime := !gem.Support && gem.CastTime == 0
	if len(gem.Levels) == 0 || missingCastTime || !finite(gem.CastTime) || gem.CastTime < 0 {
		return fmt.Errorf("нет параметров камня %s", gem.ID)
	}
	if gem.Support && gem.Family == "" {
		return fmt.Errorf("нет семейства поддержки %s", gem.ID)
	}
	if err := validateGemMode(gem); err != nil {
		return err
	}
	for index, level := range gem.Levels {
		if err := validateGemLevel(gem, level, index+1); err != nil {
			return err
		}
	}
	return validateGemStats(gem)
}

func validateGemStats(gem Gem) error {
	seen := make(map[string]bool)
	for _, stat := range gem.ConstantStats {
		if stat.Name == "" || seen[stat.Name] || !finite(stat.Value) {
			return fmt.Errorf("неверное свойство камня %s", gem.ID)
		}
		seen[stat.Name] = true
	}
	return nil
}

func validateGemMode(g Gem) error {
	if g.Support {
		if g.DamageType != "" || g.Mode != "" {
			return fmt.Errorf("поддержка содержит параметры активного умения %s", g.ID)
		}
		return nil
	}
	if !slices.Contains([]string{"Fire", "Cold", "Lightning"}, g.DamageType) || !slices.Contains([]string{"Projectile", "Base"}, g.Mode) {
		return fmt.Errorf("неизвестная стихия или режим камня %s", g.ID)
	}
	return nil
}

func validateGemLevel(gem Gem, level GemLevel, expectedLevel int) error {
	if level.Level != expectedLevel || !validRequiredLevel(level.RequiredLevel) || level.RequiredIntelligence < 0 {
		return fmt.Errorf("неверный уровень камня %s", gem.ID)
	}
	for _, value := range []float64{level.DamageMin, level.DamageMax, level.CritChance, level.Mana} {
		if !finite(value) || value < 0 {
			return fmt.Errorf("неверное число камня %s", gem.ID)
		}
	}
	supportDealsDamage := gem.Support && (level.DamageMin != 0 || level.DamageMax != 0)
	if level.DamageMax < level.DamageMin || level.CritChance > 100 || supportDealsDamage {
		return fmt.Errorf("параметр вне диапазона: %s", gem.ID)
	}
	return nil
}

func validRequiredLevel(level int) bool {
	return level >= 0 && level <= 100
}

func (d *Dataset) validateItems() error {
	names := make(map[string]bool)
	for _, i := range d.catalog.Items {
		if i.Name == "" || names[i.Name] || !validRequiredLevel(i.RequiredLevel) ||
			(i.SlotType != "Ring" && i.SlotType != "Amulet") {
			return fmt.Errorf("неверная или повторная база %s", i.Name)
		}
		names[i.Name] = true
	}
	return nil
}

func (d *Dataset) validateNodes() error {
	ids := make(map[int]bool)
	for _, n := range d.catalog.Nodes {
		if n.ID < 1 || n.Name == "" || ids[n.ID] {
			return fmt.Errorf("неверный или повторный пассив %d", n.ID)
		}
		ids[n.ID] = true
		if err := d.validateEdges(n); err != nil {
			return err
		}
		if slices.Contains(n.Stats, "") {
			return fmt.Errorf("пустое свойство пассива %d", n.ID)
		}
	}
	return nil
}

func (d *Dataset) validateEdges(n Node) error {
	seen := make(map[int]bool)
	for _, id := range n.Neighbors {
		target, ok := d.Node(id)
		if !ok || id == n.ID || seen[id] || !slices.Contains(target.Neighbors, n.ID) {
			return fmt.Errorf("повреждена связь пассива %d → %d", n.ID, id)
		}
		seen[id] = true
	}
	return nil
}
