package engine

import (
	"fmt"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func addSkillCosts(r *calculation.Result, skill build.Gem, source string) {
	gemDimensions(r, skill)
	level := clientmeta.Level(skill.ID, skill.Level)
	chains := clientmeta.Actions(skill.ID)
	if len(chains) == 1 {
		root := chains[0].Root
		cost := root.Timing(skill.Level).Cost
		if life := cost["Life"]; life > 0 {
			r.Stats["BaseLifeCost"] = life
			if root.Has("Attack") {
				r.Stats["NativeLifeCostAttack"] = 1
			}
		}
		if mana, known := cost["Mana"]; level.Mana < 0 && known && hasMixedChannelCost(root.ID) {
			level.Mana = int(mana)
		}
	}
	if level.Mana >= 0 {
		r.Stats["BaseManaCost"] = float64(level.Mana)
		r.Modifiers.Add("BaseManaCost", modifier.Base, float64(level.Mana), source+".mana")
	}
	if level.Cooldown > 0 {
		r.Stats["BaseCooldown"] = level.Cooldown
		r.Modifiers.Add("BaseCooldown", modifier.Base, level.Cooldown, source+".cooldown")
	}
}

func hasMixedChannelCost(id string) bool {
	return id == bearRampageAction || id == oilBarrageAction || id == flameBreathAction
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
	if v.Speed != 0 {
		add(fmt.Sprintf("Множитель скорости атаки — %g%%", 100+v.Speed))
	}
	if root, hit, ok := clientmeta.LinkedAttack(id); ok {
		add(fmt.Sprintf("Запас применений — %d", root.Cooldown[level][0]))
		for i, part := range hit.Parts {
			label := "Первое попадание"
			if i > 0 {
				label = linkedPartName(part.ID)
			}
			if damage := part.Damage[level]; damage > 0 {
				add(fmt.Sprintf("%s — %g%% урона атаки", label, damage/100))
			}
		}
	}
	attackDetails(add, id, level)
	return lines
}
func attackDetails(add func(string), id string, level int) {
	boltTip(add, id, level)
	grenadeTip(add, id, level)
	for _, a := range clientmeta.Attacks(id) {
		if damage := a.Damage[level]; damage > 0 {
			title := fmt.Sprintf("%s — %g%% урона атаки", a.Label, float64(damage)/100)
			if weapon := weaponNames[a.Weapon]; weapon != "" {
				title += ". Требуется " + weapon
			}
			add(title)
			if a.Conversion > 0 {
				add(fmt.Sprintf("Преобразование физического урона — %g%% · %s", a.Conversion, damageLabel(a.Element)))
			}
			for _, element := range []string{"fire", "cold", "lightning", "chaos"} {
				if pct := a.SplitConversion[element]; pct > 0 {
					add(fmt.Sprintf("Преобразование физического урона — %g%% · %s", pct, damageLabel(element)))
				}
			}
		}
	}
}

func addCritical(r *calculation.Result, chance float64, source string) {
	if chance > 0 {
		r.Modifiers.Add("CritChance", modifier.Base, chance, source+".critical")
	}
	r.Modifiers.Add("CritBonus", modifier.Base, clientmeta.CritBonus(), "character.critical")
}

func (c *Calculator) held(m build.Model, slot string) equipment {
	slot += setSuffix(m.WeaponSet)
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

func (c *Calculator) addAttack(m build.Model, r *calculation.Result, source string, g build.Gem, attacks []clientmeta.Attack) string {
	index := max(1, g.StatSet) - 1
	if len(attacks) > 0 && attacks[0].Effect == tasalioChargeAction {
		return c.addTasalioAttack(m, r, g, source, attacks, index)
	}
	if len(attacks) > 0 && attacks[0].Effect == perfectSquallAction {
		return c.addPerfectSquall(m, r, g, source, attacks, index)
	}
	if len(attacks) > 0 && attacks[0].Effect == tearRealityDash {
		return c.addTearThroughReality(m, r, g, source, attacks, index)
	}
	if len(attacks) > 0 && attacks[0].Effect == bladeVortexAction {
		return c.addBladeVortex(m, r, g, source, attacks, index)
	}
	if len(attacks) > 0 && attacks[0].Effect == maligaroExtraction {
		return c.addMaligaroExtraction(m, r, g, source, attacks, index)
	}
	if len(attacks) > 0 && attacks[0].Effect == flaskBloodNova {
		return c.addFlaskBloodNova(m, r, g, source, index)
	}
	if index >= len(attacks) || attacks[index].Damage[g.Level] <= 0 {
		warn(r, source, "Для выбранного удара нет данных этого уровня.")
		return ""
	}
	action := attacks[index]
	if action.Effect == chayulaAction {
		q, ok := sequenceOf(g)
		if !ok || len(q.Linked) != 1 || q.Linked[0].ID != "SupportHandOfChayulaPlayer" {
			warn(r, source, "Не найдено связанное действие Длани Чаюлы.")
			return ""
		}
		q.describe(r)
		if q.Root.Parts[0].Has("global_always_hit") {
			r.Modifiers.Add("AlwaysHit", modifier.Base, 1, source)
		}
	}
	if action.Effect == drawDash || action.Effect == drawSlash {
		if !perfectDraw(m, r, g, source, action.Effect) {
			return ""
		}
	}
	action = chooseTimedPart(m, r, g, action, source)
	if action.Effect == oilBarrageEmpowered && configured(m, "powerCharges", 0) < 1 {
		diagnostic(r, "missing", source, "Для наэлектризованного снаряда нужен доступный заряд энергии.")
		return ""
	}
	if isPalmSkill(g.ID) && !c.hasPalmSource(m, g.ID) {
		diagnostic(r, "missing", source, palmEquipmentHint(g.ID))
		return ""
	}
	if action.Effect == crushingFearAction && !c.hasCrushingFearGloves(m) {
		diagnostic(r, "missing", source, "Это умение даруют уникальные наручи «Полёт ужаса».")
		return ""
	}
	if action.Weapon == "concoction" {
		return flaskHit(m, r, source, g, action)
	}
	if action.Effect == kineticOverloadAction {
		prepareKineticOverload(m, r, g, source)
	}
	weaponAction(m, r, g, source, action.Effect)
	if action.Effect == "FallingThunderProjectilePlayer" {
		warn(r, source, "Оценка одного снаряда при наличии заряда. Использованы шкала основного удара и суммарное преобразование в молнию. Урон самого удара не добавлен.")
	}
	main, off := c.held(m, "Weapon 1"), c.held(m, "Weapon 2")
	if action.Effect == agnarImpact && !main.isNamedUnique(agnarSwordBase, "Agnar", "Агнар") {
		diagnostic(r, "missing", source, "«Клыки Агнара» дарует уникальный меч «Агнар» в активном наборе.")
		return ""
	}
	if action.Effect == infernalStepAction {
		if !main.isNamedUnique(oroBase, "Oro's Sacrifice", "Жертва Оро") {
			diagnostic(r, "missing", source, "«Адский шаг» дарует уникальный меч «Жертва Оро» в активном наборе.")
			return ""
		}
		infernalStepStats(m, r, g, source)
	}
	if action.Effect == batwingBrumeAction {
		if !main.isNamedUnique(batwingDaggerBase, "Belmund's Bane", "Погибель Бельмунда") {
			diagnostic(r, "missing", source, "«Летучий морок» дарует уникальный кинжал «Погибель Бельмунда» в активном наборе.")
			return ""
		}
		batwingStats(m, r, g, source)
	}
	if action.Effect == bonespearHazard {
		return c.bonespearAttack(m, r, source, g, action, main, off)
	}
	if isCyclone(action.Effect) {
		return cycloneWeapon(m, r, source, g, action, main, off)
	}
	if basic, ok := basicLoadouts[action.Weapon]; ok {
		return basic.hit(m, r, source, g, action, main, off)
	}
	if action.Weapon == "shield" {
		return shieldHit(m, r, main, off, source, g, action)
	}
	if main.name == "" && off.name == "" && action.Weapon == "staff" {
		if w, ok := hollowPalm(m, r, g.Level); ok {
			r.Stats["WeaponPhysicalMin"], r.Stats["WeaponPhysicalMax"], r.Stats["WeaponSpeed"] = w.Min, w.Max, w.Speed
			attackHit(r, w, source, "tree.hollowPalm", g, action)
			return "physical"
		}
	}
	return armedHit(m, r, source, g, action, index, main, off)
}

func armedHit(m build.Model, r *calculation.Result, source string, g build.Gem, action clientmeta.Attack, index int, main, off equipment) string {
	if !validBasicWeapon(action.Effect, main, off) {
		warn(r, source, "Для обычной атаки выберите соответствующий тип оружия и число занятых рук.")
		return ""
	}
	if (r.Modifiers.Resolve("RequiresBow", nil).Known && action.Weapon != "bow") || !attackEquipment(m, main, off, action.Weapon, g.ID) {
		reportAttackWeapon(r, source, action.Weapon, main, off)
		return ""
	}
	if !prepareArmedAction(m, r, g, source, action, main, index) {
		return ""
	}
	item := "weapon." + main.definition.ID
	w := main.weapon
	swordStrikeStats(r, g, main, off, source, action.Effect)
	if pairedHammer(g.ID) && off.matchesWeapon("mace") {
		w = pairedStrike(*w, *off.weapon, r, source, g)
	}
	r.Stats["WeaponPhysicalMin"], r.Stats["WeaponPhysicalMax"] = w.Min, w.Max
	r.Stats["WeaponSpeed"] = w.Speed
	if action.Weapon == "dagger" {
		setupBlades(m, r, main, off, g, source)
	}
	if action.Effect == rendingDash || action.Effect == uniqueRendingDash {
		rendingDashStats(m, r, g, source)
	}
	attackHit(r, *w, source, item, g, action)
	return "physical"
}

func reportAttackWeapon(r *calculation.Result, source, kind string, main, off equipment) {
	name := weaponNames[kind]
	if main.name == "" && off.name == "" && name != "" {
		diagnostic(r, "missing", source, "В активном наборе нет оружия. Для этого умения требуется "+name+".")
		return
	}
	warn(r, source, "Проверьте предметы в руках активного набора. Для этого умения требуется "+name+".")
}

func validBasicWeapon(effect string, main, off equipment) bool {
	switch effect {
	case "Melee1HMacePlayer":
		return strings.Contains(main.definition.ID, "/OneHandMaces/")
	case "Melee2HMacePlayer":
		return strings.Contains(main.definition.ID, "/TwoHandMaces/")
	case "MeleeDaggerPlayer":
		return !off.matchesWeapon("dagger")
	}
	return true
}

func attackEquipment(m build.Model, main, off equipment, kind, skill string) bool {
	if kind == "martial" {
		return martialAttackWeapon(main)
	}
	if kind == "melee_or_talisman" {
		return main.matchesWeapon(kind)
	}
	if main.matchesWeapon(kind) && main.acceptsOffHand(off, kind) {
		return true
	}
	if main.weapon == nil || main.unverified || off.unverified {
		return false
	}
	if canPairStrike(main, off, skill) {
		return true
	}
	return passiveWeapon(m, main, off, kind, skill)
}

func passiveWeapon(m build.Model, main, off equipment, kind, skill string) bool {
	early := earlyPassives(m)
	if kind == "talisman" {
		return main.matchesWeapon(kind) && early.Resolve("SceptreTalisman", nil).Known && off.categoryIs("/Sceptres/", "sceptres", "скипетры") && off.rarity != "UNIQUE" && off.rarity != "УНИКАЛЬНЫЙ"
	}
	if kind == "bow" && main.matchesWeapon("bow") && early.Resolve("WandBow", nil).Known {
		return off.categoryIs("/Wands/", "wands", "жезлы")
	}
	if kind == "mace" && main.matchesWeapon("mace") && early.Resolve("GiantsBlood", nil).Known {
		return strings.Contains(off.definition.ID, "/Shields/") || off.matchesWeapon("mace")
	}
	if _, ok := clientmeta.Grenade(skill); !ok || !early.Resolve("GrenadeFlask", nil).Known {
		return false
	}
	return isMeleeBase(main.definition.ID) || main.matchesWeapon("bow")
}

var weaponNames = map[string]string{
	"cyclone_swords":     "двуручный меч или два меча",
	"talisman":           "талисман",
	"melee_or_talisman":  "оружие ближнего боя или талисман",
	"martial_or_unarmed": "воинское оружие или атака без оружия",
	"martial":            "воинское оружие",
	"two_hand_mace":      "двуручная булава",
	"concoction":         "флакон маны",
	"dual_axe":           "два одноручных топора", "dual_claw": "два когтя", "dual_mace": "две одноручные булавы",
	"dual_sword": "два одноручных меча", "dual_dagger": "два кинжала", "one_hand_sword": "одноручный меч без щита",
	"two_hand_sword": "двуручный меч", "sword_shield": "одноручный меч и щит", "off_hand_spear": "копьё во второй руке",
	"unarmed": "свободная основная рука", "flail": "кистень", "claw": "коготь", "two_hand_axe": "двуручный топор",
	"spear": "копьё", "axe": "топор", "sword": "меч", "crossbow": "самострел", "dagger": "кинжал", "mace": "булава", "staff": "боевой посох", "bow": "лук", "shield": "щит"}

func (e equipment) matchesWeapon(kind string) bool {
	if e.weapon == nil || e.unverified {
		return false
	}
	id := e.definition.ID
	switch kind {
	case "melee_or_talisman":
		return isMeleeBase(id) || e.matchesWeapon("talisman")
	case "talisman":
		return strings.Contains(id, "/Talismans/")
	case "spear":
		return strings.Contains(id, "/OneHandSpears/")
	case "axe":
		return strings.Contains(id, "/OneHandAxes/")
	case "two_hand_sword":
		return strings.Contains(id, "/TwoHandSwords/")
	case "sword":
		return strings.Contains(id, "HandSwords/")
	case "dagger":
		return strings.Contains(id, "/Daggers/")
	case "mace":
		return strings.Contains(id, "/OneHandMaces/") || strings.Contains(id, "/TwoHandMaces/")
	case "two_hand_mace":
		return strings.Contains(id, "/TwoHandMaces/")
	case "staff":
		return strings.Contains(id, "/Staves/FourQuarterstaff")
	case "crossbow":
		return strings.Contains(id, "/Crossbows/")
	case "bow":
		return strings.Contains(id, "/Bows/")
	}
	return false
}

func (e equipment) acceptsOffHand(other equipment, kind string) bool {
	if other.name == "" {
		return true
	}
	if kind == "sword" || kind == "spear" {
		return !other.unverified && strings.Contains(other.definition.ID, "/Shields/")
	}
	if kind == "dagger" {
		return other.matchesWeapon(kind) || !other.unverified && strings.Contains(other.definition.ID, "/Shields/")
	}
	if other.unverified || other.weapon != nil {
		return false
	}
	if kind == "bow" {
		return strings.Contains(other.definition.ID, "/Quivers/")
	}
	return strings.Contains(e.definition.ID, "/OneHandMaces/") && strings.Contains(other.definition.ID, "/Shields/")
}

func shieldHit(m build.Model, r *calculation.Result, main, off equipment, source string, g build.Gem, a clientmeta.Attack) string {
	if a.Shield == nil {
		return shieldSkill(m, r, source, g, a, main, off)
	}
	base := clientmeta.Level(g.ID, g.Level).BaseTime
	stats, ok := a.Shield[g.Level]
	if !ok || base <= 0 || off.unverified || !strings.Contains(off.definition.ID, "/Shields/") || strings.Contains(main.definition.ID, "/TwoHandWeapons/") {
		warn(r, source, "Для расчёта удара щитом нужен распознанный щит во второй руке активного набора.")
		return ""
	}
	armour := off.mods.Resolve("Armour", nil).Base
	steps := math.Floor(armour / 15)
	weapon := weaponStats{Min: float64(stats[0]) + steps*float64(stats[2]), Max: float64(stats[1]) + steps*float64(stats[3]), Crit: float64(stats[4]) / 100, Speed: 1 / base}
	r.Stats["ShieldArmour"] = armour
	attackHit(r, weapon, source, "shield."+off.definition.ID, g, a)
	return "physical"
}

// В одной группе могут быть удары по области и одиночные снаряды.
// Тег всего умения не определяет область конкретного попадания.
func isAreaHit(id, effect string) bool {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 {
		return false
	}
	parts := chains[0].Root.Parts
	if bolt, ok := clientmeta.Ammo(id); ok {
		parts = bolt.Shot.Parts
	}
	for _, p := range parts {
		if p.ID == effect {
			return p.Has("is_area_damage") || len(parts) > 0 && parts[0].Has("is_area_damage")
		}
	}
	return false
}

func attackHit(r *calculation.Result, w weaponStats, source, item string, g build.Gem, a clientmeta.Attack) {
	if isAreaHit(g.ID, a.Effect) {
		r.Modifiers.Add("AreaHit", modifier.Base, 1, source+"."+a.Effect)
	}
	level := clientmeta.Level(g.ID, g.Level)
	seconds := 1 / w.Speed
	if fixed := r.Stats["FixedAttackSeconds"]; fixed > 0 {
		seconds = fixed
	}
	r.Modifiers.Add("Seconds", modifier.Base, seconds, item)
	r.Modifiers.Add("Seconds", modifier.Base, level.AddedTime, source+".attackTime")
	r.Modifiers.Add("Speed.attack", modifier.More, level.Speed, source+".speed")
	if a.Speed != 0 {
		r.Modifiers.Add("Speed.attack", modifier.More, a.Speed, source+"."+a.Effect)
	}
	multiplier := float64(a.Damage[g.Level]) / 100
	r.Modifiers.Add("Damage.attack", modifier.More, multiplier-100, source+"."+a.Effect)
	addCritical(r, w.Crit, item)
	r.Stats["AttackDamagePct"] = multiplier
	r.Stats["AttackSeconds"] = r.Modifiers.Resolve("Seconds", nil).Base
	addAttackRanges(r, w, a, source, item)
	if a.Effect == shatteringSpite {
		shatteringStats(g, r, source)
	}
	if a.Effect == uniqueRendingDash || a.Effect == rendingDash {
		return
	}
	switch a.Effect {
	case chayulaAction, hollowFocusWave, flameBreathAction, oilBarrageAction, oilBarrageEmpowered, bearFuryAction, wyvernDevourAction,
		cracklingPalmBolt, gelidPalmBolt, agnarImpact, tasalioChargeAction, tasalioExplosion,
		perfectSquallAction, perfectSquallLarge, perfectSquallSmall, infernalStepAction, tearRealityDash, bladeVortexAction,
		maligaroExtraction, maligaroShard, toxicPustuleAction:
		delete(r.Stats, "AttackSeconds")
		return
	}
	if a.Weapon == "crossbow" {
		return
	}
	if a.Effect == "EvisceratePlayer" {
		diagnostic(r, "calculated", source, "В серии учтены расход зарядов, рост урона и добивания по заданному запасу здоровья.")
		return
	}
	if clientmeta.BasicAttack(a.Effect) || a.Weapon == "concoction" || r.Stats["ChannelLevel"] > 0 || a.Effect == "TempestBellSlamPlayer" || r.Stats["PoisonArrowLevel"] > 0 {
		return
	}
	if attackRule(a.Effect) {
		diagnostic(r, "calculated", source, a.Label+" — базовый удар. Последовательность попаданий учитывается в ротации.")
	} else {
		warn(r, source, a.Label+" — учтено одно попадание выбранной части умения за применение.")
	}
}

func addRange(r *calculation.Result, kind string, w weaponStats, factor float64, source string) {
	r.Modifiers.Add("DamageMin."+kind, modifier.Base, w.Min*factor, source)
	r.Modifiers.Add("DamageMax."+kind, modifier.Base, w.Max*factor, source)
}

func prepareArmedAction(m build.Model, r *calculation.Result, g build.Gem, source string, action clientmeta.Attack, main equipment, index int) bool {
	switch action.Effect {
	case moltenCrashAction:
		if !moltenCrashWeapon(main) {
			diagnostic(r, "missing", source, "Это умение дарует уникальный талисман «Ярость Хозяина» в активном наборе.")
			return false
		}
	case wyvernDevourAction:
		return prepareWyvernDevour(m, r, g, source)
	case toxicPustuleAction:
		return prepareToxicPustule(m, r, g, source, main)
	}
	return action.Weapon != "crossbow" || action.Effect == kineticOverloadAction || setupRanged(m, r, main, g, source, index)
}
