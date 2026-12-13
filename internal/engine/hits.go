package engine

import (
	"fmt"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func addSkillCosts(r *calculation.Result, skill build.Gem, source string) {
	level := clientmeta.Level(skill.ID, skill.Level)
	if level.Mana >= 0 {
		r.Stats["BaseManaCost"] = float64(level.Mana)
		r.Modifiers.Add("BaseManaCost", modifier.Base, float64(level.Mana), source+".mana")
	}
	if level.Cooldown > 0 {
		r.Stats["BaseCooldown"] = level.Cooldown
		r.Modifiers.Add("BaseCooldown", modifier.Base, level.Cooldown, source+".cooldown")
	}
}

func skillDetails(id string, level int) []row {
	v := clientmeta.Level(id, level)
	var lines []row
	add := func(text string) { lines = append(lines, row{"text": text, "size": 14}) }
	if v.Mana >= 0 {
		add(fmt.Sprintf("Базовый расход маны — %d", v.Mana))
	}
	if v.Cooldown > 0 {
		add(fmt.Sprintf("Перезарядка — %g с", v.Cooldown))
	}
	if v.AddedTime > 0 {
		add(fmt.Sprintf("Добавочное время атаки — %g с", v.AddedTime))
	}
	if crit := clientmeta.CritChance(id, level); crit > 0 {
		add(fmt.Sprintf("Базовый шанс критического удара — %g%%", crit))
	}
	for _, a := range clientmeta.Attacks(id) {
		if damage := a.Damage[level]; damage > 0 {
			add(fmt.Sprintf("%s — %g%% урона оружия", a.Label, float64(damage)/100))
		}
	}
	return lines
}

func addCritical(r *calculation.Result, chance float64, source string) {
	if chance > 0 {
		r.Modifiers.Add("CritChance", modifier.Base, chance, source+".critical")
	}
	r.Modifiers.Add("CritBonus", modifier.Base, clientmeta.CritBonus(), "character.critical")
}

func (c *Calculator) held(m build.Model, slot string) equipment {
	if m.WeaponSet == 2 {
		slot += " Swap"
	}
	item, err := findItem(m, m.Slots[slot])
	if err != nil {
		return equipment{}
	}
	e := c.parseItem(item.Raw)
	if !compatible(e, slot) {
		return equipment{}
	}
	return e
}

func (c *Calculator) addAttack(m build.Model, r *calculation.Result, source string, g build.Gem, attacks []clientmeta.Attack, supports []build.Gem) string {
	index := max(1, g.StatSet) - 1
	if index >= len(attacks) || attacks[index].Damage[g.Level] <= 0 {
		warn(r, source, "Для выбранного удара нет данных этого уровня.")
		return ""
	}
	e := c.held(m, "Weapon 1")
	if !e.mace() {
		warn(r, source, "Для расчёта атаки нужна распознанная булава в основной руке активного набора.")
		return ""
	}
	other := c.held(m, "Weapon 2")
	if !e.acceptsOffHand(other) {
		warn(r, source, "Для этого сочетания предметов в руках урон атаки пока не рассчитан.")
		return ""
	}
	for _, s := range supports {
		if s.Enabled {
			warn(r, source, "Не учтена поддержка атаки "+s.Name+".")
		}
	}
	attackHit(r, e, source, g, attacks[index])
	return "physical"
}

func (e equipment) mace() bool {
	return e.weapon != nil && !e.unverified && (strings.Contains(e.definition.ID, "/OneHandMaces/") || strings.Contains(e.definition.ID, "/TwoHandMaces/"))
}

func (e equipment) acceptsOffHand(other equipment) bool {
	if other.name == "" {
		return true
	}
	return !other.unverified && other.weapon == nil && !strings.Contains(e.definition.ID, "/TwoHandMaces/") && strings.Contains(other.definition.ID, "/Shields/")
}

func attackHit(r *calculation.Result, e equipment, source string, g build.Gem, action clientmeta.Attack) {
	w := e.weapon
	item := "weapon." + e.definition.ID
	r.Modifiers.Add("DamageMin.physical", modifier.Base, w.Min, item)
	r.Modifiers.Add("DamageMax.physical", modifier.Base, w.Max, item)
	r.Modifiers.Add("Seconds", modifier.Base, 1/w.Speed, item)
	r.Modifiers.Add("Seconds", modifier.Base, clientmeta.Level(g.ID, g.Level).AddedTime, source+".attackTime")
	multiplier := float64(action.Damage[g.Level]) / 100
	r.Modifiers.Add("Damage.attack", modifier.More, multiplier-100, source+"."+action.Effect)
	addCritical(r, w.Crit, item)
	r.Stats["WeaponPhysicalMin"], r.Stats["WeaponPhysicalMax"] = w.Min, w.Max
	r.Stats["WeaponSpeed"], r.Stats["AttackDamagePct"] = w.Speed, multiplier
	r.Stats["AttackSeconds"] = r.Modifiers.Resolve("Seconds", nil).Base
	warn(r, source, action.Label+" — учтён физический урон одной булавы. Для вторичного эффекта принято одно срабатывание за применение.")
}
