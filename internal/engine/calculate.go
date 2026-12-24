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
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/resistance"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func (c *Calculator) GenerateBuild(ctx context.Context, id *uint32, level uint32) (string, error) {
	if level < 1 || level > 100 {
		return "", fmt.Errorf("уровень должен быть от 1 до 100")
	}
	classID := c.classes[0].ID
	if id != nil {
		classID = int(*id)
	}
	class, err := c.class(classID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`<PathOfBuilding2><Build dataRevision="%s" level="%d" className="%s" ascendClassName="None" mainSocketGroup="1"/><Tree activeSpec="1"><Spec classId="%d" ascendClassId="0" treeVersion="%s" nodes="%d"/></Tree><Skills activeSkillSet="1"><SkillSet id="1"/></Skills><Items activeItemSet="1"><ItemSet id="1"/></Items><Config activeConfigSet="1"><ConfigSet id="1"/></Config><Notes/></PathOfBuilding2>`, revision(), level, class.Name, class.ID, native.CurrentVersion(), class.Start), ctx.Err()
}

func (c *Calculator) equip(ctx context.Context, d *build.Document, change build.EquipmentEdit) (*build.Document, error) {
	updated, err := d.Edited(build.Edit{Equipment: &change}, c.data)
	if err != nil {
		return nil, err
	}
	return updated, c.ValidateEquipment(ctx, updated, change.Slot)
}

func (c *Calculator) Compare(ctx context.Context, a, b *build.Document) (calculation.Comparison, error) {
	return calculation.Compare(ctx, c, a, b)
}
func warn(r *calculation.Result, path, message string) {
	diagnostic(r, "unsupported", path, message)
}
func messages(issues []build.Issue) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range issues {
		if !pending(v) || seen[v.Message] {
			continue
		}
		seen[v.Message] = true
		out = append(out, v.Message)
	}
	return out
}

func (c *Calculator) Calculate(ctx context.Context, d *build.Document) (calculation.Result, error) {
	r := calculation.Result{DataID: dataID, DataSHA256: c.hash, Mode: source, Status: "partial", Stats: map[string]float64{}}
	m, err := d.Model()
	if err != nil {
		return r, err
	}
	if err = checkVersion(d, m.TreeVersion, native.CurrentVersion(), revision()); err != nil {
		return r, err
	}
	r.InputSHA256, err = d.InputSHA256()
	if err != nil {
		return r, err
	}
	return c.calculateModel(ctx, m, r)
}

func (c *Calculator) calculateModel(ctx context.Context, m build.Model, r calculation.Result) (calculation.Result, error) {
	r.Issues = slices.Clone(m.Issues)

	if len(c.Gems) == 0 {
		warn(&r, "catalog", "Для справочника камней и баз предметов подключите локальный client-data.json.")
	}
	m, detached := c.connected(m)
	m = validateWeaponSets(m, &r)
	m = c.validHands(m, &r)
	for _, id := range detached {
		if id == 18849 {
			warn(&r, "tree.18849", "В 1.0.1 узел «Несущая зиму» объединён с узлом «Несущая бурю». Перераспределите очки восхождения Ткача бурь.")
			continue
		}
		warn(&r, fmt.Sprintf("tree.%d", id), fmt.Sprintf("Узел %d отсоединён или недоступен. Его свойства и самоцвет исключены.", id))
	}
	r, err := c.evaluate(ctx, m, r)
	if message := rules.Warning(); message != "" {
		warn(&r, "rules.package", message)
	}
	if err == nil {
		describeCalculation(&r)
		describeRotation(m, &r)
	}
	return r, err
}

// evaluate получает уже проверенную часть дерева или отдельную копию для подсказки.
func (c *Calculator) evaluateSkill(ctx context.Context, m build.Model, r calculation.Result) (calculation.Result, error) {
	result, _, err := c.skillWithEvents(ctx, m, r)
	return result, err
}

// Для основной группы оставляем условия до завершения ротации.
// Вторичные группы передают свои попадания через damageGroup.
func (c *Calculator) skillWithEvents(ctx context.Context, m build.Model, r calculation.Result) (calculation.Result, native.Conditions, error) {
	affinities := c.addGear(m, &r)
	kind := hitConditions(m, &r)
	m = withSpellLevels(m, &r)
	encounter, valid := c.encounter(m, &r)
	element := c.addMainSkill(m, &r)
	tree, err := treeAtStart(m, &r, encounter, affinities)
	if err != nil {
		return r, nil, err
	}
	if err := afterHitEvasion(m, &r, tree, encounter); err != nil {
		return r, nil, err
	}
	c.applySkillPassives(m, &r, tree, kind, encounter)
	applySupportParameters(m, &r)
	manifestBonuses(&r)
	applyArcaneEffect(r.Modifiers)
	umbralSouls(m, &r)
	resourcePassives(m, &r)
	c.utilitySkills(m, &r)
	c.persistentSkills(m, &r)
	applySkillScope(&r, primaryGem(m))
	swapAilmentChance(&r)
	applyManaBonuses(&r)
	conduit(m, &r)
	if drain := r.Stats["ScalesManaDrain"]; drain > 0 {
		r.Stats["ManaLossPerSecond"] += drain
	}
	shieldThresholds(&r)
	passiveStats(&r)
	chosenPassives(m, &r)
	reportFlasks(&r)
	affinityRates(m, &r)
	native.Rates(max(1, m.Level), r.Stats, &r.Modifiers)
	clientRecovery(m, &r)
	reflectedCurses(&r)
	addResistances(m, &r)
	affinityDerived(m, &r)
	if valid {
		linkedPresence(m, &r, &encounter)
		reportIncoming(m, &r)
		encounter.Apply(m.Level, r.Stats, r.Modifiers)
		assumption(&r, "defence.estimate", native.EstimateWarning)
	}
	preparePact(m, &r)
	applyCombatTiming(m, &r)
	if r.Stats["GrantedEventLevel"] > 0 {
		prepareHit(&r, kind, encounter, valid)
	}
	if r.Stats["ChainAttack"] > 0 {
		prepareHit(&r, kind, encounter, valid)
		finishSequence(m, &r)
	}
	if valid && kind != "" {
		finishLinked(&r, encounter, m)
	}
	addPointBudget(m, &r)
	finishArctic(&r, element)
	finishFlaskBloodNova(m, &r)
	estimateOngoing(&r, primaryGem(m))
	estimateFungalSpores(m, &r)
	if r.Stats["WeaponObject"] > 0 {
		prepareHit(&r, "melee", encounter, valid)
	}
	if kind != "" && element != "" && r.Modifiers.Resolve("Seconds", nil).Known {
		estimateHit(&r, kind, element, encounter, valid)
		prepareFlash(&r, encounter, m)
	}
	if needsCombatEvents(m, &r, tree) {
		return r, encounter.Conditions, ctx.Err()
	}
	return r, nil, ctx.Err()
}

func (c *Calculator) applySkillPassives(m build.Model, r *calculation.Result, tree *native.Result, kind string, encounter native.Encounter) {
	r.Modifiers = tree.Modifiers
	applyCounters(m, r, encounter)
	clientCombat(m, r, encounter.Conditions)
	if r.Modifiers.Resolve("CompanionWeaponDamage", nil).Known {
		main := c.held(m, "Weapon 1")
		if main.weapon != nil && !main.unverified {
			r.Stats["CompanionWeaponBase"] = (main.weapon.Min + main.weapon.Max) / 2
		}
	}
	combatPassives(m, r, kind, encounter)
	ascendancyEffects(m, r, encounter)
	advancedQuality(m, r)

	skillBuffs(m, r, kind)
	closeProjectile(m, r, kind)
	addCharacterStats(r, tree)
	c.grantedSkills(m, r, tree.Nodes)
	if encounter.Conditions["dagger"] || r.Modifiers.Resolve("KalguurGrant", nil).Known || r.Modifiers.Resolve("MaxWardCostPct", nil).Known {
		bladeProperties(r)
	} else if r.Modifiers.Resolve("RunicWard", nil).Known || r.Modifiers.Resolve("WardFromDefence", nil).Known || r.Modifiers.Resolve("WardFromShield", nil).Known {
		wardProperties(r)
	}
	c.linkedSkill(m, r)
	equipmentPassives(m, r)
	reserveResources(m, r, c.reservationGems)
	if step := r.Stats["SurgePerMissing"]; step > 0 && r.Stats["Mana"] > 0 {
		missingMana := max(0, r.Stats["Mana"]-configured(m, "initialMana", r.Stats["ManaUnreserved"]))
		r.Modifiers.Add("ArcaneSurgeEffect", modifier.Increase, step*math.Floor(10*missingMana/r.Stats["Mana"]), "tree.missingMana")
	}
}

func applyCombatTiming(m build.Model, r *calculation.Result) {
	encounterEvents(m, r)
	conditionalEvents(m, r)
	eventStats(r)
	applyTiming(r)
	if pct := r.Modifiers.Resolve("PactCostPct", nil).Base; pct > 0 {
		pact(supportAction{m, r, "support.pact"}, pct, r.Modifiers.Resolve("PactMore", nil).Base)
	}
	if s := r.Stats; s["RechargeBypassSeconds"] > 0 && m.Config["secondsSinceStun"].Value != "" && configured(m, "secondsSinceStun", 0) < s["RechargeBypassSeconds"] {
		s["EnergyShieldRechargeDelay"] = 0
	}
}

func needsCombatEvents(m build.Model, r *calculation.Result, tree *native.Result) bool {
	if r.Stats["AffinitySteps"] > 0 || combatInputs(m) || hasThornRange(r.Modifiers) {
		return true
	}
	for _, node := range tree.Nodes {
		if len(node.ClientEffects) > 0 {
			return true
		}
	}
	return false
}

func addCharacterStats(r *calculation.Result, tree *native.Result) {
	s := r.Stats
	missingPassives(r, tree.Nodes)
	for _, line := range tree.Issues {
		warn(r, "tree", line)
	}
	s["Str"], s["Dex"], s["Int"] = tree.Totals.Strength, tree.Totals.Dexterity, tree.Totals.Intelligence
	for key, base := range tree.DefenceBase {
		s[key+"Base"] = base
	}
	addDefence(r, "Armour", tree.Totals.Armour)
	addDefence(r, "Evasion", tree.Totals.Evasion)
	addDefence(r, "EnergyShield", tree.Totals.EnergyShield)
	for _, key := range []string{"LifeBonus", "ManaBonus", "SpiritBonus"} {
		s[key] = r.Modifiers.Resolve(key, nil).Apply(0, modifier.Exact)
	}
	s["PassivePoints"] = float64(tree.Points)
	s["AscendancyPoints"] = float64(tree.AscendancyPoints)
	for key, value := range tree.Stats {
		s["tree."+key] = value
	}
}

func addResistances(m build.Model, r *calculation.Result) {
	level := 1
	if raw := m.Config["areaLevel"].Value; raw != "" {
		value, ok := parseNumber(raw)
		if !ok || math.Trunc(value) != value {
			warn(r, "config.areaLevel", "Для расчёта сопротивлений укажите целый уровень области от 1 до 100.")
			return
		}
		level = int(value)
	}
	stats, err := resistance.Calculate(level, &r.Modifiers)
	if err != nil {
		warn(r, "config.areaLevel", "Сопротивления не рассчитаны, "+err.Error()+".")
		return
	}
	maps.Copy(r.Stats, stats)
}

func addDefence(r *calculation.Result, stat string, value float64) {
	if value < 0 || math.IsInf(value, 0) || math.IsNaN(value) {
		warn(r, stat, "Недопустимый результат расчёта защиты. Проверьте свойства "+stat+".")
		return
	}
	r.Stats[stat] = value
}

func activeNodes(m build.Model) ([]int, map[int]string) {
	nodes := []int{}
	choices := map[int]string{}
	for _, id := range m.Nodes {
		key := strconv.Itoa(id)
		mode := m.PassiveAllocations[key]
		if mode.Weapon() != 0 && mode.Weapon() != m.WeaponSet {
			continue
		}
		nodes = append(nodes, id)
		if attr := m.PassiveAttributes[key]; attr != "" {
			choices[id] = string(attr)
		}
	}
	return nodes, choices
}

func (c *Calculator) addGear(m build.Model, r *calculation.Result) affinityPlan {
	equipped := c.equipped(m)
	early := earlyPassives(m)
	seen := map[int]string{}
	for _, slot := range slices.Sorted(maps.Keys(equipped)) {
		if strings.HasPrefix(slot, "Charm ") && early.Resolve("NoCharm", nil).Known {
			continue
		}
		id := equipped[slot]
		if first, ok := seen[id]; ok {
			warn(r, fmt.Sprintf("item.%d.%s", id, slot), "Предмет уже учтён в слоте "+first+". Повторное применение пропущено.")
			continue
		}
		start := len(r.Modifiers)
		if c.applyItem(m, r, slot, id) {
			clientItem(r.Modifiers[start:], early, slot)
			seen[id] = slot
		}
	}
	return c.addAffinities(m, r, seen)
}

func slotVisible(slot string, weaponSet int) bool {
	if !strings.HasPrefix(slot, "Weapon ") {
		return true
	}
	return slotSet(slot) == weaponSet
}

func (c *Calculator) equipped(m build.Model) map[string]int {
	equipped := make(map[string]int, len(m.Slots)+len(m.PassiveJewels))
	maps.Copy(equipped, m.Slots)
	nodes, _ := activeNodes(m)
	for _, node := range nodes {
		if id := m.PassiveJewels[strconv.Itoa(node)]; id > 0 && c.sockets[node] {
			equipped[fmt.Sprint("Socket ", node)] = id
		}
	}
	for slot, id := range equipped {
		if id == 0 || !slotVisible(slot, m.WeaponSet) {
			delete(equipped, slot)
		}
	}
	return equipped
}

func compatible(e equipment, slot string) bool {
	if strings.HasPrefix(slot, "Socket ") {
		slot = "Jewel"
	}
	slot = strings.TrimSuffix(slot, " Third")
	if slot == "Ring 3" {
		slot = "Ring 2"
	}
	return slices.Contains(e.allowed, slot)
}

func (c *Calculator) applyItem(m build.Model, r *calculation.Result, slot string, id int) bool {
	source := fmt.Sprintf("item.%d.%s", id, slot)
	it, err := findItem(m, id)
	if err != nil {
		warn(r, source, err.Error())
		return false
	}
	e := c.parseItem(it.Raw)
	if !compatible(e, slot) {
		warn(r, source, "База неоднозначна или не соответствует слоту. Предмет не учтён.")
		return false
	}
	if err := slotRestriction(m, slot, e); err != nil {
		diagnostic(r, "invalid", source, err.Error()+". Предмет не учтён.")
		return false
	}
	if slot == "Helmet" || slot == "Boots" || slot == "Gloves" {
		r.Modifiers.Add("EquippedStrengthRequirement", modifier.Base, float64(e.requires()[0]), source)
	}
	applyItemPassives(m, r, slot, source, &e)
	if strings.HasPrefix(slot, "Weapon 2") && equippedFocus(m, e) {
		reduceFocus(&e)
	}
	if e.unverified {
		warn(r, source, "Не удалось однозначно определить базу «"+e.name+"». Проверьте свойства и требования.")
	}
	_, _, linked := clientmeta.LinkedAttack(primaryGem(m).ID)
	if strings.HasPrefix(slot, "Weapon ") {
		r.Modifiers.Add("WeaponAccuracy", modifier.Base, e.mods.Resolve("Accuracy", nil).Base, source)
		if e.categoryIs("/Wands/", "wands", "жезлы") && earlyPassives(m).Resolve("WandBow", nil).Known {
			reduceFocus(&e)
		}
	}
	source = itemDefences(r, slot, source, e)
	itemModifiers(r, slot, source, e)
	specialItemLines(m, r, source, e, linked)
	return true
}

func specialItemLines(m build.Model, r *calculation.Result, source string, e equipment, linked bool) {
	for _, line := range e.unknown {
		if shatteringItemLine(m, r, line.Line, source+"."+line.Source, e) || oroItemLine(r, e, line.Line, source+"."+line.Source) {
			continue
		}
		if grantFeastingBlade(m, r, line.Line, source+"."+line.Source) || grantHeart(&r.Modifiers, line.Line, source+"."+line.Source) {
			continue
		}
		if flaskBloodNovaBeltLine(r, e, line.Line, source+"."+line.Source) {
			continue
		}
		if linked && linkedLine(r, source, line) {
			continue
		}
		if line.Line == "Hits treat Frozen Enemy Monster Elemental Resistance values as inverted" && !linked {
			invertFrozen(m, r, source, line)
			continue
		}
		warn(r, source+"."+line.Source, fmt.Sprintf("%s — не учтено свойство «%s»", e.name, line.Line))
	}
}

func linkedLine(r *calculation.Result, source string, line unsupportedLine) bool {
	if line.Line == "Blind Chilled Enemies on Hit" {
		r.Modifiers.Add("BlindChilled", modifier.Base, 1, source+"."+line.Source)
		return true
	}
	return addLinkedItem(&r.Modifiers, line.Line, source+"."+line.Source)
}

func invertFrozen(m build.Model, r *calculation.Result, source string, line unsupportedLine) {
	if m.Config["enemyFrozen"].Value == "true" {
		r.Modifiers.Add("InvertFrozen", modifier.Base, 1, source+"."+line.Source)
		r.Stats["FrozenTarget"] = 1
	} else if m.Config["enemyFrozen"].Value == "" {
		missing(r, "enemyFrozen", "Для обращения сопротивлений укажите, заморожена ли цель при попадании.")
	}
}

func itemModifiers(r *calculation.Result, slot, source string, e equipment) {
	for _, mod := range e.mods {
		if mod.Stat == "EnergyShield" && mod.Kind == modifier.Base && mod.Source == "base" {
			if slot == "Helmet" {
				r.Modifiers.Add("HelmetBaseShield", modifier.Base, mod.Value, source)
			}
			if strings.HasSuffix(e.definition.Name, " Focus") {
				r.Modifiers.Add("FocusBaseShield", modifier.Base, mod.Value, source)
			}
		}
		mod.Source = source + "." + mod.Source
		r.Modifiers = append(r.Modifiers, mod)
	}
}

// Штрафы из KeywordPopups клиента 27353744. Используем требования базы.
func movementPenalty(slot string, e equipment) float64 {
	req := e.definition.Requires
	if req == [3]int{} || e.unverified {
		return 0
	}
	str, other := req[0] > 0, req[1]+req[2] > 0
	if slot == "Body Armour" {
		if !str {
			return 3
		}
		if other {
			return 4
		}
		return 5
	}
	if !str || !strings.Contains(e.definition.ID, "/Shields/") {
		return 0
	}
	if other {
		return 1.5
	}
	return 3
}

func itemDefences(r *calculation.Result, slot, source string, e equipment) string {
	if slot == "Helmet" || slot == "Gloves" || slot == "Boots" {
		r.Modifiers.Add(slot+"ItemArmour", modifier.Base, e.mods.Resolve("Armour", nil).Base, source)
		r.Modifiers.Add(slot+"ItemEvasion", modifier.Base, e.mods.Resolve("Evasion", nil).Base, source)
		r.Modifiers.Add("OuterBaseEvasion", modifier.Base, e.mods.Resolve("Evasion", nil).Base, source)
		r.Modifiers.Add(slot+"ItemES", modifier.Base, e.mods.Resolve("EnergyShield", nil).Base, source)
	}
	if slot == "Body Armour" {
		r.Modifiers.Add("BodyEquipped", modifier.Base, 1, source)
		for _, k := range []string{"Armour", "Evasion", "EnergyShield"} {
			r.Modifiers.Add("BodyBase"+k, modifier.Base, e.mods.Resolve(k, nil).Base, source)
		}
	}
	if strings.Contains(e.definition.ID, "/Quivers/") {
		source += ".quiver"
	}
	if strings.Contains(e.definition.ID, "/Shields/") {
		for _, k := range []string{"Armour", "Evasion", "EnergyShield"} {
			r.Modifiers.Add("ShieldItem"+k, modifier.Base, e.mods.Resolve(k, nil).Base, source)
		}
	}
	if penalty := movementPenalty(slot, e); penalty > 0 {
		r.Modifiers.Add("EquipmentSlow", modifier.More, -penalty, source)
	}
	if strings.Contains(e.definition.ID, "/Armours/") {
		r.Modifiers.Add("ItemArmour", modifier.Base, e.mods.Resolve("Armour", nil).Base, source)
	}
	return source
}

// Снижение относится только к свойствам фокуса. Исходный предмет остаётся в каталоге.
func reduceFocus(e *equipment) {
	e.mods = slices.Clone(e.mods)
	for i, mod := range e.mods {
		if mod.Value > 0 && mod.Source != "base" {
			e.mods[i].Value = math.Trunc(mod.Value * .5)
		}
	}
}

func applyItemPassives(m build.Model, r *calculation.Result, slot, source string, e *equipment) {
	if slot == "Gloves" && stonefistAllocated(m) {
		stonefist(m.Level, e, r, source)
	}
	if e.runes.invalid == "" && len(e.runes.selected) > 0 {
		r.Modifiers.Add("EquippedRunes", modifier.Base, float64(len(e.runes.selected)), source)
		if nodes, _ := activeNodes(m); slices.Contains(nodes, 42253) {
			bondedRunes(r, e.runes, source)
		}
	}
	if strings.HasPrefix(slot, "Charm ") {
		r.Modifiers.Add("EquippedCharms", modifier.Base, 1, source)
	}
}

func applySkillScope(r *calculation.Result, skill build.Gem) {
	if clientmeta.ChargeAction(skill.ID).Kind == "warcry" && r.Modifiers.Resolve("FreeWarcryCooldown", nil).Known {
		r.Stats["FreeWarcry"] = 1
	}
	if r.Modifiers.Resolve("Triggered", nil).Known && clientmeta.IsSpell(skill.ID) {
		r.Modifiers.Add("Damage.spell", modifier.Increase, r.Modifiers.Resolve("TriggeredSpellDamage", nil).Increased, "trigger.spell")
	}
	for _, rule := range []struct{ tag, from, to string }{
		{"CreatesFissure", "FissureDamage", "Damage"}, {"Herald", "HeraldDamage", "Damage"},
		{"Fragment", "FragmentArea", "SkillArea"}, {"Fragment", "FragmentFreeze", "FreezeBuildup"},
		{"Curse", "CurseDuration", "SkillDuration"},
		{"Banner", "BannerArea", "SkillArea"}, {"Banner", "BannerGlory", "GloryGeneration"},
		{"Warcry", "WarcryDamage", "Damage"}, {"Fragment", "FragmentDamage", "Damage"}, {"Mark", "MarkUseSpeed", "Speed"},
		{"Grenade", "GrenadeCooldown", "CooldownRecovery"}, {"Grenade", "GrenadeArea", "SkillArea"},
		{"Slam", "SlamArea", "SkillArea"}, {"Plant", "PlantDamage", "Damage"}, {"Grenade", "GrenadeDamage", "Damage"},
		{"Warcry", "WarcryCooldown", "CooldownRecovery"}, {"Offering", "OfferingDuration", "SkillDuration"},
		{"Warcry", "WarcryArea", "SkillArea"}, {"Warcry", "WarcrySpeed", "Speed"}, {"Banner", "BannerDuration", "SkillDuration"},
		{"Channel", "ChannelDamage", "Damage"}, {"Channel", "ChannelSpeed", "Speed"},
	} {
		if v := r.Modifiers.Resolve(rule.from, nil); v.Known && clientmeta.HasTag(skill.ID, rule.tag) {
			r.Modifiers.Add(rule.to, modifier.Increase, v.Increased, "skill."+rule.tag)
		}
	}
	if clientmeta.HasTag(skill.ID, "Slam") && !r.Modifiers.Resolve("Triggered", nil).Known {
		if chance := r.Modifiers.Resolve("ManualSlamAftershock", nil).Base; chance > 0 {
			r.Modifiers.Add("AftershockChance", modifier.Base, chance, "skill.slam")
		}
		addPer(&r.Modifiers, "ManualAftershockArea", "AftershockArea", 1)
	}
	if r.Modifiers.Resolve("AftershockChance", nil).Known {
		assumption(r, "rotation.aftershock", "Повторный толчок рассчитан как дополнительное попадание по той же цели. Задержка и выход цели из области не моделируются.")
	}
	applyActiveSkillScope(r, skill)
}

func elementalSkillSpeed(r *calculation.Result, skill build.Gem) {
	if speed := r.Modifiers.Resolve("ElementalSpeed", nil); speed.Known {
		for _, tag := range []string{"Fire", "Cold", "Lightning"} {
			if clientmeta.HasTag(skill.ID, tag) {
				r.Modifiers.Add("Speed.attack", modifier.Increase, speed.Increased, "skill.elemental")
				r.Modifiers.Add("Speed.spell", modifier.Increase, speed.Increased, "skill.elemental")
				break
			}
		}
	}
}

func applyActiveSkillScope(r *calculation.Result, skill build.Gem) {
	elementalSkillSpeed(r, skill)
	_, _, linked := clientmeta.LinkedAttack(skill.ID)
	if linked || len(clientmeta.Attacks(skill.ID)) > 0 {
		if v := r.Modifiers.Resolve("AttackCostEfficiency", nil); v.Known {
			r.Modifiers.Add("ManaCostEfficiency", modifier.Increase, v.Increased, "attack.cost")
		}
		return
	}
	if pct := r.Modifiers.Resolve("SpellLifeInstead", nil).Base; pct > 0 && clientmeta.IsSpell(skill.ID) {
		r.Modifiers.Add("LifeInstead", modifier.Base, pct, "spell.cost")
	}
	if v := r.Modifiers.Resolve("SpellArea", nil); v.Known && clientmeta.HasTag(skill.ID, "Spell") && clientmeta.HasTag(skill.ID, "Area") {
		r.Modifiers.Add("SkillArea", modifier.Increase, v.Increased, "spell.area")
	}
}

func (c *Calculator) addMainSkill(m build.Model, r *calculation.Result) string {
	if m.MainGroup < 1 || m.MainGroup > len(m.Groups) {
		return ""
	}
	group := m.Groups[m.MainGroup-1]
	if !group.Enabled || len(group.Gems) == 0 {
		return ""
	}
	skill := group.Gems[0]
	if !skill.Enabled {
		return ""
	}
	r.Skill = skill.Name
	source := gemSource(m.MainGroup, 1, skill)

	i := slices.IndexFunc(c.Gems, func(g gem) bool { return g.ID == skill.ID && !g.Support })
	if i < 0 {
		warn(r, source, "Основного камня нет в локальном каталоге.")
		return ""
	}
	if separateSkill(skill) {
		return ""
	}
	return c.supportedMain(m, r, group, source, i)
}

const flameWallID = "Metadata/Items/Gems/SkillGemFlameWall"

func addSpell(r *calculation.Result, skill build.Gem, source string, damage []any) string {
	ongoing := addOngoing(r, skill, source)
	if skill.ID == flameWallID && ongoing {
		// Стена накладывает горение. Диапазон урона огнём не является отдельным попаданием.
		addCastTime(r, skill.ID, source)
		assumption(r, source+".wall", "Цель остаётся в огне. Учтён постепенный урон стены без дополнительного попадания. Дополнительный урон пролетающих сквозь неё снарядов не учтён.")
		return ""
	}
	if skill.StatSet > 1 {
		damage = clientmeta.Variants(skill.ID)[skill.StatSet].Damage[skill.Level]
		warn(r, source, "Для выбранного варианта рассчитано одно попадание за применение. Условия срабатывания и повторы не учтены.")
	}
	if len(damage) != 3 {
		return missingSpellDamage(r, skill, source, ongoing)
	}
	if spellFlag(skill.ID, skill.StatSet, "is_area_damage") {
		r.Modifiers.Add("AreaSpell", modifier.Base, 1, source)
	}
	if skill.ID == arcticID {
		arcticProperties(r, skill, source)
		addCritical(r, clientmeta.CritChance(skill.ID, skill.Level), source)
		return addGemDamage(r, damage, source)
	}
	addCastTime(r, skill.ID, source)
	addCritical(r, clientmeta.CritChance(skill.ID, skill.Level), source)
	return addGemDamage(r, damage, source)
}

func addCastTime(r *calculation.Result, id, source string) {
	seconds := r.Modifiers.Resolve("Seconds", nil)
	if seconds.Known {
		r.Stats["CastSeconds"] = seconds.Base
		return
	}
	value := clientmeta.CastSeconds(id)
	if value == 0 {
		warn(r, source, "Неизвестно базовое время применения. Укажите его в условиях.")
		return
	}
	r.Modifiers.Add("Seconds", modifier.Base, value, source+".castTime")
	r.Stats["CastSeconds"] = value
}

func (c *Calculator) ResolveSkillGroup(ctx context.Context, d *build.Document, e build.SkillGroupEdit) (*build.Document, error) {
	return c.resolveGroup(ctx, d, e, nil)
}
func (c *Calculator) resolveGroup(ctx context.Context, d *build.Document, e build.SkillGroupEdit, sockets *int) (*build.Document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	change := build.GemsEdit{GroupID: e.GroupID, Enabled: true, Delete: e.Delete, SupportSockets: sockets}
	if e.GroupID > 0 {
		m, err := d.Model()
		if err != nil {
			return nil, err
		}
		if e.GroupID > len(m.Groups) {
			return nil, fmt.Errorf("группа не найдена")
		}
		old := m.Groups[e.GroupID-1]
		change.Label = old.Label
		change.Enabled = old.Enabled
	}
	if e.Label != nil {
		change.Label = *e.Label
	}
	for _, v := range e.Gems {
		change.Gems = append(change.Gems, build.GemInput{ID: v.ID, Level: v.Level, Quality: v.Quality, Enabled: v.Enabled == nil || *v.Enabled})
	}
	return d.Edited(build.Edit{Gems: &change}, c.data)
}

func (c *Calculator) NormalizeProgression(ctx context.Context, d *build.Document) (*build.Document, error) {
	_, err := c.Calculate(ctx, d)
	return d, err
}

func (c *Calculator) mainDamage(m build.Model, r *calculation.Result, skill build.Gem, source string, i int) string {
	switch skill.ID {
	case detonateID:
		detonateStats(r, skill, source)
		return ""
	case valakosChargeGem:
		return c.addValakosCharge(m, r, skill, source)
	case galvanicFieldGem:
		return c.addGalvanicField(m, r, skill, source)
	case fungalTerrainGem:
		return addFungalTerrain(m, r, skill, source)
	case surgeGem:
		describeSurge(r, skill, source)
		return ""
	case chaosSurgeGem:
		describeChaosSurge(r, skill, source)
		return ""
	case geminiSurgeGem:
		describeGeminiSurge(r, skill, source)
		return ""
	case expressionGem:
		describeExpression(r, skill, source)
		return ""
	case detonateMinionID:
		describeDetonateMinion(r, skill, source)
		return ""
	}
	describeMountedGlory(m, r, skill)
	c.describeBrinerot(m, r, skill, source)
	describeMutewind(r, skill)
	if c.weaponObject(m, r, skill, source) {
		return ""
	}
	if c.prepareProjectileVortex(m, r, skill, source) {
		return ""
	}
	if element := addVolatileCore(m, r, skill, source); element != "" {
		return element
	}
	return c.actionDamage(m, r, skill, source, i)
}

func (c *Calculator) actionDamage(m build.Model, r *calculation.Result, skill build.Gem, source string, i int) string {
	switch skill.ID {
	case frostflameID, chargedflameID:
		describeBlueFlame(r, skill, source)
		return ""
	case corpseCloudID:
		describeCorpseCloud(m, r, skill, source)
		return ""
	}
	if c.prepareActor(m, r, skill, source) || prepareRiteBase(r, skill, source) || fieldSkill(r, skill, source) {
		return ""
	}
	if c.prepareSequence(m, r, skill, source) {
		return ""
	}
	return c.baseDamage(m, r, skill, source, i)
}

func (c *Calculator) baseDamage(m build.Model, r *calculation.Result, skill build.Gem, source string, i int) string {
	if v := clientmeta.ChargeAction(skill.ID); v.Kind == "warcry" {
		return addWarcry(r, skill, v, source)
	}
	if v, ok := clientmeta.Summon(skill.ID); ok {
		addMinionBase(r, skill, v, source)
		return ""
	}
	if skill.ID == darkEffigy || skill.ID == flameEffigy {
		return addEffigy(m, r, skill, source)
	}
	if a, ok := heraldHit(skill.ID); ok {
		return c.addHerald(m, r, skill, a, source)
	}
	if attacks := clientmeta.Attacks(skill.ID); len(attacks) > 0 {
		return c.addAttack(m, r, source, skill, attacks)
	}
	return c.directSpell(r, skill, source, i)
}

func (c *Calculator) directSpell(r *calculation.Result, skill build.Gem, source string, i int) string {
	switch skill.ID {
	case remnantsID:
		return ""
	case stormID:
		v := clientmeta.StormHit(skill.Level)
		if v[1] == 0 {
			warn(r, source, "Нет данных о стихийной буре для этого уровня.")
			return ""
		}
		r.Modifiers.Add("CannotCrit", modifier.Base, 1, source)
		r.Modifiers.Add("Seconds", modifier.Base, 0.25, source)
		r.Stats["BaseDuration"] = 5
		return addGemDamage(r, []any{"lightning", v[0], v[1]}, source)
	}
	return addSpell(r, skill, source, c.Gems[i].Damage[skill.Level])
}

func missingSpellDamage(r *calculation.Result, skill build.Gem, source string, ongoing bool) string {
	if ongoing {
		if _, ok := r.Stats["BaseDotDPS"]; ok {
			addCastTime(r, skill.ID, source)
		}
		return ""
	}
	if skill.ID == ragingSpiritsID || describePending(r, skill, source) {
		return ""
	}
	warn(r, source, actionLimit(skill.ID))
	return ""
}

func (c *Calculator) supportedMain(m build.Model, r *calculation.Result, group build.Group, source string, i int) string {
	skill := c.supportedLevel(group, r)
	if hasSummon(skill) {
		skill = leveledSummon(group.Gems, r.Modifiers)
	} else {
		applySkillStats(r, skill, source, m.Config["piercedEnemy"].Value == "true")
		spellHitEffects(r, skill, source)
		if bonus := r.Stats["MoreAgainstChilled"]; bonus > 0 && m.Config["enemyChilled"].Value == "true" {
			r.Modifiers.Add("Damage.hit", modifier.More, bonus, source+".quality")
		}
	}
	addSkillCosts(r, skill, source)
	c.addSupports(m, r, m.MainGroup, group.Gems)
	applyProximity(m, r)
	partDimensions(r, skill)
	eventParameters(m, r, skill, source)
	return c.mainDamage(m, r, skill, source, i)
}

func separateSkill(skill build.Gem) bool {
	if castsSocketedSpells(skill.ID) {
		return true
	}
	if _, ok := clientmeta.Automatic(skill.ID); ok || clientmeta.ChargeAction(skill.ID).Kind == "freeze" {
		return true
	}
	if _, _, ok := clientmeta.LinkedAttack(skill.ID); ok {
		return true
	}
	if _, ok := utilityAction(skill.ID); ok {
		return true
	}
	return false
}
