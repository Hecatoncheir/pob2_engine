package engine

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

var hoverStats = []struct{ key, label string }{
	{"Life", "Здоровье"}, {"Mana", "Мана"}, {"Spirit", "Дух"},
	{"LifeUnreserved", "Свободно здоровья"}, {"ManaUnreserved", "Свободно маны"}, {"SpiritUnreserved", "Свободно духа"},
	{"Str", "Сила"}, {"Dex", "Ловкость"}, {"Int", "Интеллект"},
	{"Armour", "Броня"}, {"Evasion", "Уклонение"}, {"EnergyShield", "Энергощит"},
	{"FireResist", "Огонь, %"}, {"ColdResist", "Холод, %"}, {"LightningResist", "Молния, %"}, {"ChaosResist", "Хаос, %"},
	{"FireResistOverCap", "Запас огня, %"}, {"ColdResistOverCap", "Запас холода, %"}, {"LightningResistOverCap", "Запас молнии, %"}, {"ChaosResistOverCap", "Запас хаоса, %"},
	{"tree.melee", "Ближний бой, %"}, {"tree.spell", "Урон чар, %"}, {"tree.attack", "Урон атак, %"},
	{"BlockChance", "Шанс блока, %"}, {"EffectiveHitPool", "Эффективное здоровье ≈"}, {"EstimatedHitTaken", "Урон после защиты ≈"},
	{"HitChance", "Попадание, %"}, {"EvadeChance", "Уклонение от удара, %"},
	{"Deflection", "Отклонение ударов"}, {"EstimatedDeflectChance", "Отклонение удара, %"},
	{"EstimatedPhysicalReduction", "Снижение физического урона, %"}, {"EstimatedPhysicalHitTaken", "Получаемый физический урон"},
	{"Accuracy", "Меткость"}, {"ManaRegenPerSecond", "Мана в секунду"}, {"LifeRegenPerSecond", "Здоровье в секунду"},
	{"EnergyShieldRechargePerSecond", "Перезарядка щита в секунду"}, {"EnergyShieldRechargeDelay", "Задержка перезарядки щита, с"},
	{"MovementSpeedPct", "Скорость передвижения, %"}, {"ProjectileSpeedPct", "Скорость снарядов, %"},
	{"MinionDamagePct", "Урон приспешников, %"}, {"MinionLifePct", "Здоровье приспешников, %"},
	{"MinionAttackSpeedPct", "Скорость атак приспешников, %"}, {"MinionCastSpeedPct", "Скорость чар приспешников, %"},
	{"MinionMovementSpeedPct", "Скорость приспешников, %"}, {"MinionCritBonusPct", "Бонус критического урона приспешников, %"},
	{"SkillDurationPct", "Длительность эффекта, %"}, {"CooldownRecoveryPct", "Скорость перезарядки, %"},
	{"FullDPS", "Суммарный DPS ≈"}, {"TotalDPS", "DPS умения ≈"}, {"AilmentDPS", "DPS состояний ≈"},
	{"AverageDamage", "Среднее попадание"}, {"HitDPS", "DPS попадания"},
}

func (c *Calculator) comparePath(ctx context.Context, t *build.TreeNodeTooltip, m build.Model, mode build.TreeAllocationMode) {
	if mode == build.AllocationWeaponSet1 {
		m.WeaponSet = 1
	}
	if mode == build.AllocationWeaponSet2 {
		m.WeaponSet = 2
	}
	before, err := c.evaluate(ctx, m, calculation.Result{Stats: map[string]float64{}})
	if err != nil {
		t.Note = err.Error()
		return
	}
	c.appendImpact(ctx, t, "Только узел", before, m, mode, t.Path[:1])
	if len(t.Path) > 1 {
		c.appendImpact(ctx, t, fmt.Sprintf("Весь путь · %d очк.", t.Points), before, m, mode, t.Path)
	}
}

// Изолированная оценка одного узла умышленно не достраивает путь до него.
func (c *Calculator) appendImpact(ctx context.Context, t *build.TreeNodeTooltip, label string, before calculation.Result, m build.Model, mode build.TreeAllocationMode, ids []uint32) {
	m.Nodes = slices.Clone(m.Nodes)
	m.PassiveAllocations = maps.Clone(m.PassiveAllocations)
	if m.PassiveAllocations == nil {
		m.PassiveAllocations = map[string]build.TreeAllocationMode{}
	}
	for _, id := range ids {
		m.Nodes = append(m.Nodes, int(id))
		if mode == build.AllocationWeaponSet1 || mode == build.AllocationWeaponSet2 {
			m.PassiveAllocations[strconv.Itoa(int(id))] = mode
		}
	}
	after, err := c.evaluate(ctx, m, calculation.Result{Stats: map[string]float64{}})
	if err != nil {
		t.Note = err.Error()
		return
	}
	lines := statDifferences(before.Stats, after.Stats)
	if treeWarnings(after) > treeWarnings(before) {
		lines = append(lines, "Часть эффектов пути не учтена")
	}
	if len(lines) == 0 {
		return
	}
	t.Lines = append(t.Lines, build.TreeTooltipLine{Size: 15, Text: label})
	for _, s := range lines {
		t.Lines = append(t.Lines, build.TreeTooltipLine{Size: 14, Text: s})
	}
}

func treeWarnings(r calculation.Result) int {
	count := 0
	for _, issue := range r.Issues {
		if issue.Path == "tree" {
			count++
		}
	}
	return count
}

func statDifferences(before, after map[string]float64) []string {
	var lines []string
	for _, s := range hoverStats {
		old, known := before[s.key]
		value, ok := after[s.key]
		if !ok || math.Abs(value-old) < 0.005 || (!known && !strings.HasPrefix(s.key, "tree.")) {
			continue
		}
		if base, found := strings.CutSuffix(s.key, "Unreserved"); found && value-old == after[base]-before[base] {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s  %+.6g", s.label, value-old))
	}
	return lines
}
