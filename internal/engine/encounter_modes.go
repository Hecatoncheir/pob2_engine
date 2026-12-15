package engine

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func combatMode(m build.Model) string {
	switch mode := m.Config["combatMode"].Value; mode {
	case "opening", "combat", "manual":
		return mode
	}
	if m.Config["initialShield"].Value != "" || m.Config["incomingInterval"].Value != "" {
		return "combat"
	}
	for _, k := range []string{"hitRecently", "fullEnergyShield", "hasEnergyShield"} {
		if m.Config[k].Value != "" {
			return "manual"
		}
	}
	return "opening"
}

func prepareShield(m *build.Model, r *calculation.Result) {
	mode := combatMode(*m)
	if raw := m.Config["combatMode"].Value; raw != "" && raw != mode {
		missing(r, "combatMode", "Выберите доступный режим состояния персонажа.")
	}
	m.Config["combatMode"] = build.ConfigValue{Type: "string", Value: mode}
	if mode != "combat" {
		delete(m.Config, "initialShield")
		delete(m.Config, "incomingInterval")
	}
	switch mode {
	case "manual":
		if m.Config["hasEnergyShield"].Value == "false" && m.Config["fullEnergyShield"].Value == "true" {
			missing(r, "hasEnergyShield", "Полный щит не может одновременно отсутствовать. Уточните состояние персонажа.")
		}
		if m.Config["hasEnergyShield"].Value == "false" && m.Config["fullEnergyShield"].Value == "" {
			setFlag(m, "fullEnergyShield", false)
		}
		return
	case "opening":
		setFlag(m, "hitRecently", false)
		setFlag(m, "hasEnergyShield", false)
		setFlag(m, "fullEnergyShield", false)
		return
	}
	prepareTimeline(m, r)
}

func prepareTimeline(m *build.Model, r *calculation.Result) {
	if m.Config["hitRecently"].Value == "" {
		setFlag(m, "hitRecently", false)
	}
	if m.Config["initialShield"].Value != "" {
		setFlag(m, "hasEnergyShield", configured(*m, "initialShield", 0) > 0)
	} else {
		setFlag(m, "hasEnergyShield", true)
	}
	setFlag(m, "fullEnergyShield", false)
	if m.Config["incomingInterval"].Value == "" {
		diagnostic(r, "info", "rotation.incoming", "Интервал не задан. Бой моделируется без входящих попаданий.")
	}
}

// В начале боя учитываем явно заданные события и состояние жизни.
// В ручном режиме отсутствие ввода не эквивалентно отключённому флагу.
func targetConditions(m build.Model, flags native.Conditions) {
	active := func(key string) bool { return m.Config[key].Value == "true" }
	flags["enemyUnique"] = active("enemyUnique")
	flags["enemyBurning"] = flags["enemyBurning"] || active("enemyIgnited")
	flags["enemyElementalAilment"] = flags["enemyElementalAilment"] || active("enemyIgnited") || active("enemyShocked") || active("enemyChilled") || active("enemyFrozen")
	flags["enemyAiling"] = flags["enemyElementalAilment"] || flags["enemyBleeding"] || flags["enemyPoisoned"]
	flags["enemyImmobilised"] = flags["enemyImmobilised"] || flags["enemyPinned"] || active("enemyFrozen") || active("enemyHeavyStunned")
}

func initialConditions(m build.Model, flags native.Conditions) {
	targetConditions(m, flags)
	recentConditions(m, flags)
	if flags["lifeFlaskUsed"] || flags["manaFlaskUsed"] {
		flags["flaskUsed"] = true
	}
	if m.Config["enemyHeavyStunned"].Value == "true" {
		flags["enemyStunned"] = true
	}
	if v := m.Config["enemyFrozen"].Value; v != "" {
		flags["enemyFrozen"] = v == "true"
	}

	if flags["lowLife"] {
		flags["notFullLife"] = true
	}
	if flags["dagger"] || m.Config["enemyRare"].Value != "" || m.Config["enemyUnique"].Value != "" {
		flags["rareOrUnique"] = m.Config["enemyRare"].Value == "true" || m.Config["enemyUnique"].Value == "true"
	}
	if v := m.Config["enemyHeavyStunned"].Value; v != "" {
		flags["enemyHeavyStunned"] = v == "true"
	}
	openingConditions(m, flags)
}

func recentConditions(m build.Model, flags native.Conditions) {
	for _, key := range []string{"enemyIgnited", "enemyShocked", "enemyDazed", "enemyChilled"} {
		if v := m.Config[key].Value; v != "" {
			flags[key] = v == "true"
		}
	}
	if flags["twoHandStunRecently"] {
		flags["stunnedEnemyRecently"] = true
	}
	if flags["powerSpentRecently"] {
		flags["powerSpentLastEight"] = true
	}
	if flags["ignited"] {
		flags["damagingAilment"] = true
	}
}

func openingConditions(m build.Model, flags native.Conditions) {
	if m.Config["combatMode"].Value != "opening" {
		return
	}
	for _, key := range []string{"stunnedEnemyRecently", "twoHandStunRecently", "triggeredRecently", "animalRecently", "bleedConsumedRecently", "powerSpentLastEight",
		"humanRecently", "enemyStunned", "enemyMaimed", "leftPresence", "powerGainedRecently", "lifeFlaskUsed", "flaskUsed", "corpseConsumedRecently", "chilledRecently", "ignitedRecently", "enemyUndead", "enemyHindered", "parrying", "inStealth", "stealthBrokenRecently", "enemyHighAlert", "enemyLowLife", "shapeshifted", "impaleLastEight", "damagingAilmentLastEight", "powerSpentRecently", "frenzySpent", "minionDiedRecently", "manaFlaskUsed", "allyNearby",
		"shieldRechargeStarted", "lowLife", "notFullLife", "stunnedRecently", "killedRecently", "pinnedRecently", "meleeHitLastEight", "projectileHitLastEight", "enemyHeavyStunned"} {
		if _, ok := flags[key]; !ok {
			flags[key] = false
		}
	}
}

// При нулевой ёмкости щита бонус за полный щит не действует.
func treeAtStart(m build.Model, r *calculation.Result, e native.Encounter) (*native.Result, error) {
	if e.Conditions == nil {
		e.Conditions = native.Conditions{}
	}
	activeSkillConditions(m, e)
	clientConditions(m, r, e)
	if value := m.Config["currentRage"].Value; value != "" {
		r.Modifiers.Add("CurrentRage", modifier.Base, configured(m, "currentRage", 0), "config.currentRage")
	}
	openingCritConditions(m, r, e)
	nodes, choices := activeNodes(m)
	travelChoices(m, r, nodes, choices)
	situationalBonuses(m, r, e.Conditions, earlyPassives(m))
	if n := min(10, configured(m, "tailwindStacks", 0)); n > 0 && slices.Contains(nodes, 30) {
		r.Modifiers.Add("Evasion", modifier.Increase, 10*n, "tree.tailwind")
	}
	allocate := func() (*native.Result, error) {
		return native.AllocatedWithConditions(m.Class, m.AscendancyID, nodes, choices, r.Modifiers, e.Conditions)
	}
	tree, err := allocate()
	if err == nil && tree.Modifiers.Resolve("VirtuousBarrier", nil).Known {
		addMotes(m, r)
		tree, err = allocate()
	}
	if err != nil || m.Config["combatMode"].Value != "opening" || tree.Totals.EnergyShield <= 0 {
		return tree, err
	}
	e.Conditions["hasEnergyShield"] = true
	e.Conditions["fullEnergyShield"] = true
	return allocate()
}

func openingCritConditions(m build.Model, r *calculation.Result, e native.Encounter) {
	if e.Conditions["dagger"] {
		for _, key := range []string{"critLastEight", "hitRecently"} {
			if _, ok := e.Conditions[key]; !ok {
				e.Conditions[key] = false
				assumption(r, "config."+key, "Для расчёта без заданного условия принято отсутствие события — "+conditionName(key)+".")
			}
		}
	}
	if m.Config["combatMode"].Value == "opening" && m.Config["critRecently"].Value == "" {
		e.Conditions["critRecently"] = false
	}
}

func activeSkillConditions(m build.Model, e native.Encounter) {
	for _, group := range m.Groups {
		if !included(group, true) {
			continue
		}
		id := group.Gems[0].ID
		if id == decoyID || id == "Metadata/Items/Gems/SkillGemShroud" {
			e.Conditions["hasShades"] = true
		}
		if _, _, ok := clientmeta.LinkedAttack(id); ok {
			e.Conditions["linkedHazard"] = true
		}
	}
}

func estimateEnabled(m build.Model) bool {
	return m.Config["thresholdMode"].Value == "" || m.Config["thresholdMode"].Value == "estimate"
}

// Выбор ряда — допущение модели для сравнения сборок. В таблице GGG
// нет расшифровки этих колонок как порогов конкретного монстра.
func referenceColumn(m build.Model, kind string) string {
	if kind == "default" {
		if m.Config["enemyUnique"].Value == "true" {
			return "52"
		}
		if m.Config["enemyRare"].Value == "true" {
			return "48"
		}
	}
	switch kind {
	case "unique", "mapBoss", "pinnacle":
		return "52"
	case "magic", "rare":
		return "48"
	default:
		return "20"
	}
}

func estimateAilments(m *build.Model, r *calculation.Result, level int, kind string) {
	if !estimateEnabled(*m) || m.Config["enemyAilmentThreshold"].Value != "" || kind == "" {
		return
	}
	data := clientmeta.Opponents()
	column := referenceColumn(*m, kind)
	base := data.ReferenceCurves[column][level-1]
	source := fmt.Sprintf("ориентир по уровню %d из DefaultMonsterStats, ряд %s", level, column)
	if life := r.Stats["EnemyLife"]; life > 0 {
		base = life
		source = "ориентир по итоговому здоровью цели"
	}
	if kind == "mapBoss" || kind == "pinnacle" {
		base *= 1 + data.BossThresholdPct[level]/100
	}
	value := math.Round(base)
	if value < 1 || value > 1e12 {
		return
	}
	m.Config["enemyAilmentThreshold"] = build.ConfigValue{Type: "number", Value: strconv.FormatFloat(value, 'f', 0, 64)}
	r.Stats["EstimatedAilmentThreshold"] = value
	assumption(r, "target.ailments", fmt.Sprintf("Порог состояний ≈ %.0f. Использован %s. Это оценка для сравнения сборок, точное значение для этой цели неизвестно.", value, source))
}

func (p *stormPlan) estimateElectrocution(m build.Model, r *calculation.Result) {
	if !p.electrocution || !estimateEnabled(m) || m.Config["electrocutionThreshold"].Value != "" || p.target.Threshold <= 0 {
		return
	}
	scale := clientmeta.Opponents().Electrocution["ElectrocuteDamageScale"]
	value := math.Max(1, math.Ceil(p.target.Threshold/scale))
	p.electrocutionThreshold = value
	r.Stats["EstimatedElectrocutionThreshold"] = value
	r.Stats["TargetElectrocutionThreshold"] = value
	assumption(r, "target.electrocution", fmt.Sprintf("Урон до электризации ≈ %.0f. Модель делит порог состояний на коэффициент клиента %g. Изменения порога после срабатывания не моделируются.", value, scale))
}

// Уклонение до первого удара и после успешного попадания — разные состояния.
// Сохраняем остальные условия боя, исходные модификаторы и набор оружия.
func afterHitEvasion(m build.Model, r *calculation.Result, tree *native.Result, e native.Encounter) error {
	r.Stats["EvasionAfterHit"] = tree.Totals.Evasion
	if e.Conditions["hitEnemyRecently"] {
		return nil
	}
	pending := slices.ContainsFunc(tree.Nodes, func(n native.Node) bool {
		return slices.Contains(n.Missing, "hitEnemyRecently") || slices.ContainsFunc(n.Lines, func(line string) bool {
			return strings.HasSuffix(strings.ToLower(line), " if you have hit an enemy recently")
		})
	})
	if !pending {
		return nil
	}
	flags := maps.Clone(e.Conditions)
	flags["hitEnemyRecently"] = true
	nodes, choices := activeNodes(m)
	after, err := native.AllocatedWithConditions(m.Class, m.AscendancyID, nodes, choices, r.Modifiers, flags)
	if err != nil {
		return err
	}
	r.Stats["EvasionAfterHit"] = after.Totals.Evasion
	return nil
}
