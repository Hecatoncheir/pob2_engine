package engine

import (
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type encounterField struct{ key, name, kind string }

var encounterFields = []encounterField{
	{"enemyLevel", "Уровень противника (1–100)", "integer"},
	{"enemyEvasion", "Уклонение противника до ослепления", "float"},
	{"enemyAccuracy", "Меткость противника до ослепления", "float"},
	{"enemyDistance", "Расстояние от источника удара до цели, м", "float"},
	{"physicalHit", "Физический урон удара до защиты", "float"},
	{"fireHit", "Урон удара огнём до защиты", "float"},
	{"coldHit", "Урон удара холодом до защиты", "float"},
	{"lightningHit", "Урон удара молнией до защиты", "float"},
	{"chaosHit", "Урон удара хаосом до защиты", "float"},
	{"unblockable", "Удар нельзя заблокировать", "check"},
	{"frozen", "Персонаж заморожен", "check"},
	{"stunned", "Персонаж оглушён", "check"},
	{"ignited", "Персонаж подожжён", "check"},
	{"blockedRecently", "Недавно заблокирован удар умением блока", "check"},
	{"manaFlaskUsed", "За последние 8 с использован флакон маны", "check"},
	{"evadeChance", "Итоговая вероятность уклонения, %", "float"},
	{"moving", "Персонаж движется", "check"},
	{"rolledRecently", "Персонаж недавно совершил перекат", "check"},
	{"enduranceSpent", "За последние 8 с потрачен заряд выносливости", "check"},
	{"shieldRechargeStarted", "За последние 2 с началась перезарядка щита", "check"},
	{"lowLife", "Здоровье персонажа на низком уровне", "check"},
	{"killedRecently", "Недавно убит противник", "check"},
	{"pinnedRecently", "Недавно обездвижен противник", "check"},
	{"meleeHitLastEight", "За последние 8 с нанесён удар в ближнем бою", "check"},
	{"projectileHitLastEight", "За последние 8 с нанесён удар снарядом атаки", "check"},
	{"stunnedRecently", "Персонаж недавно был оглушён", "check"},
	{"notFullLife", "Здоровье персонажа неполное", "check"},
	{"enemyBrokenArmour", "Броня противника полностью разрушена", "check"},
	{"sprinting", "Персонаж бежит спринтом", "check"},
	{"surrounded", "Персонаж окружён", "check"},
	{"shapeshifted", "Персонаж в форме зверя", "check"},
	{"leeching", "Персонаж похищает ресурс", "check"},
	{"channelling", "Персонаж поддерживает умение", "check"},
	{"companionNearby", "Спутник в присутствии персонажа", "check"},
	{"minionsInPresence", "Приспешники находятся в области действия Нечестивой мощи героя", "check"},
	{"unholyMight", "Активна Нечестивая мощь (+30% урона хаосом от исходного урона)", "check"},
	{"breachLevel", "Уровень умения «Проход в Разлом» для огней Чаюлы (1–40)", "integer"},
	{"purpleFlames", "Активные фиолетовые огни Чаюлы (0–10)", "integer"},
	{"demonFormLevel", "Уровень активной Формы демона (0 — отключена, 1–40)", "integer"},
	{"demonflame", "Заряды Демонического пламени (обычно до 10)", "integer"},
	{"hasTotem", "Есть активный тотем", "check"},
	{"hasEnergyShield", "У персонажа остался энергетический щит", "check"},
	{"fullEnergyShield", "Энергетический щит полон", "check"},
	{"enemyLowLife", "У цели осталось не более 35% здоровья", "check"},
	{"critRecently", "Недавний критический удар", "check"},
	{"virtuousBarrier", "Барьер добродетели активен", "check"},
	{"strengthMotes", "Частицы силы", "integer"},
	{"dexterityMotes", "Частицы ловкости", "integer"},
	{"intelligenceMotes", "Частицы интеллекта", "integer"},
	{"critLastEight", "Критический удар за последние 8 секунд", "check"},
	{"hitRecently", "Персонаж недавно получил удар", "check"},
	{"hitEnemyRecently", "Персонаж недавно попал по врагу", "check"},
	{"blinded", "Персонаж ослеплён", "check"},
	{"pinned", "Персонаж пригвождён", "check"},
	{"heavyStunned", "Персонаж тяжело оглушён", "check"},
	{"inStealth", "Герой в скрытности", "check"},
	{"stealthBrokenRecently", "Герой недавно вышел из скрытности", "check"},
	{"enemyBlinded", "Противник ослеплён", "check"},
	{"enemyPinned", "Противник пригвождён", "check"},
	{"enemyUndead", "Цель относится к нежити", "check"},
	{"enemyHindered", "На цель действует помеха", "check"},
	{"parrying", "Персонаж парирует удар", "check"},
	{"enemyBurning", "Цель горит", "check"},
	{"enemyHighAlert", "Цель в состоянии повышенной готовности", "check"},
	{"enemyImmobilised", "Цель обездвижена", "check"},
	{"enemyPoisoned", "Цель отравлена", "check"},
	{"enemyElementalAilment", "На цели есть стихийное состояние", "check"},
	{"impaleLastEight", "За последние 8 с извлечён прокол", "check"},
	{"damagingAilmentLastEight", "За последние 8 с наложено наносящее урон состояние", "check"},
	{"powerSpentRecently", "Недавно потрачен заряд энергии", "check"},
	{"frenzySpent", "За последние 8 с потрачен заряд ярости", "check"},
	{"minionDiedRecently", "Недавно погиб приспешник", "check"},
	{"allyNearby", "В присутствии героя есть союзник", "check"},
	{"enemyBleeding", "У противника кровотечение", "check"},
}

func isEncounterField(key string) bool {
	return slices.ContainsFunc(encounterFields, func(f encounterField) bool { return f.key == key })
}

func readField(e *native.Encounter, field encounterField, text string) bool {
	if field.kind == "check" {
		if text != "true" && text != "false" {
			return false
		}
		e.Conditions[field.key] = text == "true"
		return true
	}
	n, ok := parseNumber(text)
	if !ok || n < 0 {
		return false
	}
	switch field.key {
	case "enemyLevel":
		if n < 1 || n > 100 || math.Trunc(n) != n {
			return false
		}
		e.EnemyLevel = int(n)
	case "enemyAccuracy":
		e.EnemyAccuracy = &n
	case "enemyEvasion":
		e.EnemyEvasion = &n
	case "enemyDistance":
		e.Distance = n
	case "physicalHit":
		e.PhysicalHit = n
	case "fireHit":
		e.FireHit = n
	case "lightningHit":
		e.LightningHit = n
	case "coldHit":
		e.ColdHit = n
	case "chaosHit":
		e.ChaosHit = n
	case "evadeChance":
		if n > 100 {
			return false
		}
		e.EvadeChance = &n
	}
	return true
}

func (c *Calculator) encounter(m build.Model, r *calculation.Result) (native.Encounter, bool) {
	e := native.Encounter{Conditions: native.Conditions{}}
	valid := true
	for _, field := range encounterFields {
		value := m.Config[field.key].Value
		if value != "" && !readField(&e, field, value) {
			warn(r, "config."+field.key, "Проверьте поле «"+field.name+"». Оценка боя недоступна.")
			valid = false
		}
	}
	if e.EnemyLevel == 0 && m.Config["areaLevel"].Value != "" {
		field := encounterField{key: "enemyLevel"}
		valid = readField(&e, field, m.Config["areaLevel"].Value) && valid
	}
	if e.EnemyLevel == 0 && valid {
		e.EnemyLevel = profileLevel(m)
	}
	if manual := r.Modifiers.Resolve("HitChance", nil); manual.Known {
		e.HitChance = &manual.Base
	}
	e.Conditions.Expand()
	setWeaponConditions(e.Conditions, c.held(m, "Weapon 1"))
	off := native.Conditions{}
	second := c.held(m, "Weapon 2")
	setWeaponConditions(off, second)
	e.Conditions["holdingShield"] = !second.unverified && strings.Contains(second.definition.ID, "/Shields/")
	e.Conditions["withinTwoMetres"] = e.Distance <= 2
	e.Conditions["dualWielding"] = e.Conditions["oneHanded"] && off["oneHanded"]
	initialConditions(m, e.Conditions)
	e.AddConditions(&r.Modifiers)
	return e, valid
}

// Сопоставляем ID активного оружия. Само название предмета или выбранное
// умение не подтверждают, какой предмет сейчас в руке.
func setWeaponConditions(flags native.Conditions, main equipment) {
	if main.unverified || main.definition.ID == "" {
		return
	}
	id := main.definition.ID
	flags["dagger"] = strings.Contains(id, "/Daggers/")
	flags["crossbow"] = strings.Contains(id, "/Crossbows/")
	flags["bow"] = strings.Contains(id, "/Bows/")
	flags["quarterstaff"] = strings.Contains(id, "/Staves/FourQuarterstaff")
	flags["oneHanded"] = strings.Contains(id, "/OneHandWeapons/")
	flags["twoHanded"] = strings.Contains(id, "/TwoHandWeapons/")
	flags["meleeWeapon"] = isMeleeBase(id)
	flags["oneHandedMelee"] = flags["oneHanded"] && flags["meleeWeapon"]
	flags["twoHandedMelee"] = flags["twoHanded"] && flags["meleeWeapon"]
}

func isMeleeBase(id string) bool {
	for _, token := range []string{"OneHandMaces/", "TwoHandMaces/", "/Staves/FourQuarterstaff", "/Spears/", "/Flails/", "HandSwords/", "HandAxes/", "/Daggers/", "/Claws/"} {
		if strings.Contains(id, token) {
			return true
		}
	}
	return false
}
