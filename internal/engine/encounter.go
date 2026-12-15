package engine

import (
	"fmt"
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
	{"twoHandStunRecently", "Недавно оглушили врага двуручным оружием ближнего боя", "check"},
	{"stunnedEnemyRecently", "Недавно оглушили врага", "check"},
	{"triggeredRecently", "Недавно сработало умение", "check"},
	{"damagingAilment", "Персонаж под действием наносящего урон состояния", "check"},
	{"animalRecently", "Недавно приняли облик животного", "check"},
	{"buriedBlade", "В зоне присутствия находится погребённый клинок", "check"},
	{"bleedConsumedRecently", "Недавно поглотили кровотечение", "check"},
	{"powerSpentLastEight", "За последние 8 с израсходован заряд энергии", "check"},
	{"implantedAttribute", "Вживлённые камни — 1 сила, 2 ловкость, 3 интеллект", "integer"},
	{"shiftDuration", "Время в другом облике перед возвратом в человеческий, с", "float"},
	{"humanElapsed", "Секунд после возврата в человеческий облик", "float"},
	{"blocksLastTen", "Блоков за последние 10 с", "integer"},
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
	{"parriedMelee", "Перед боем парирован удар ближнего боя", "check"},
	{"parriedProjectile", "Перед боем парирован снаряд", "check"},
	{"collectLifeRemnants", "Сразу подбирать сгустки жизни", "check"},
	{"powerGainedRecently", "Недавно получен заряд энергии", "check"},
	{"flaskUsed", "За последние 8 с использован флакон", "check"},
	{"lifeFlaskUsed", "За последние 8 с использован флакон здоровья", "check"},
	{"corpseConsumedRecently", "Недавно поглощён труп", "check"},
	{"humanRecently", "Недавно принят человеческий облик", "check"},
	{"ignitedRecently", "Недавно подожгли врага", "check"},
	{"chilledRecently", "Недавно охладили врага", "check"},
	{"enemyMaimed", "Противник искалечен", "check"},
	{"enemyStunned", "Противник оглушён", "check"},
	{"leftPresence", "Цель недавно вышла из области присутствия", "check"},
	{"stunCount", "Сколько раз персонаж был недавно оглушён", "integer"},
	{"enemiesWithinTwo", "Враги в радиусе 2 м", "integer"},
	{"blindedInPresence", "Ослеплённые враги в присутствии героя", "integer"},
	{"empoweredAttack", "Атака усилена", "check"},
	{"openingBlow", "Удар считается начальным", "check"},
	{"sandDiskPhysical", "Физический урон попадания песчаного диска до защиты цели", "float"},
	{"sandDiskCount", "Попадания песчаных дисков в серии", "integer"},
	{"sandDiskInterval", "Интервал между попаданиями песчаных дисков, с", "float"},
	{"defensiveStyle", "Защитный стиль (1 — отсрочка, 2 — переполнение, 3 — отклонение)", "integer"},
	{"deflectedRecently", "Недавно отклонил удар", "check"},
	{"chaosWeave", "Нити хаоса (1 — поджог, 2 — заморозка, 3 — шок, 4 — случайная смена)", "integer"},
	{"expressionLevel", "Уровень Стихийного выражения (1–40)", "integer"},
	{"elementalStormLevel", "Уровень дарованной Стихийной бури (1–40)", "integer"},
	{"cascadeOverlap", "Попадания дополнительных толчков по цели (0–3)", "integer"},
	{"readyStanceRecently", "Недавно использовано умение из стойки готовности", "check"},
	{"currentRage", "Текущая ярость", "integer"},
	{"enemyElectrocuted", "Враг наэлектризован", "check"},
	{"enemyBloodBoils", "Враг под действием кипения крови", "check"},
	{"openWeakness", "У врага открыта уязвимость", "check"},
	{"tailwindStacks", "Заряды Попутного ветра перед действием (0–10)", "integer"},
	{"sandsPhase", "Фаза Песков времени, с (0–20)", "float"},
	{"minionCritRecently", "Приспешники недавно нанесли критический удар", "check"},
	{"enemyCursedByYou", "Цель проклята персонажем", "check"},
	{"corpseLife", "Здоровье трупа для взрыва", "float"},
	{"enemyDemon", "Цель относится к демонам", "check"},
	{"concentrationPct", "Оставшаяся концентрация врага, %", "float"},
	{"spentCombo", "Потрачено очков комбо", "integer"},
	{"initialTotemLife", "Остаток здоровья ближайшего тотема", "float"},
	{"idolCount", "Число установленных идолов вне редактора рун", "integer"},
	{"otherAugments", "Прочие вставки помимо рун редактора и идолов", "integer"},
	{"spentGlory", "Потрачено славы", "integer"},
	{"movedMetres", "Пройдено метров перед атакой", "float"},
	{"secondsBeforeRoll", "Время накопления перьев перед перекатом, с", "float"},
	{"summonedTotems", "Тотемов установлено за бой", "integer"},
	{"timeLostRadius", "Базовый радиус неуникального самоцвета", "float"},
	{"incomingCritical", "Входящее попадание критическое (урон уже включает бонус)", "check"},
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
	{"farProjectiles", "Специализация снарядов — усиление вдали (выкл. — вблизи)", "check"},
	{"deflectInStealth", "В тени — отклонять все удары (выкл. — сохранять скрытность при отклонении)", "check"},
	{"warriorStart", "Следопыт — старт воина (выкл. — чародейки)", "check"},
	{"prosperoCoins", "Экипировано монет Просперо", "integer"},
	{"uniqueBossKills", "Убито уникальных боссов", "integer"},
	{"bloodLossOnKill", "Потеря крови цели при убийстве", "float"},
	{"mountainTeachings", "Уроки горы перед действием (0–30)", "integer"},
	{"lastTeachingSeconds", "Секунд с последнего получения уроков горы", "float"},
	{"immobilisedEnemy", "Только что обездвижен противник", "check"},
	{"surgeLevel", "Уровень стихийного всплеска (1–40)", "integer"},
	{"surgeHits", "Попадания всплеска у цели за атаку", "float"},
	{"uniqueTamedBeast", "Призван уникальный приручённый зверь", "check"},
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
	if !ok || n < 0 || field.kind == "integer" && n != math.Trunc(n) {
		return false
	}
	return setEncounterNumber(e, field, n)
}

func setEncounterNumber(e *native.Encounter, field encounterField, n float64) bool {
	switch field.key {
	case "sandDiskCount":
		return n <= 1000
	case "sandDiskInterval":
		return n <= 120
	case "sandDiskPhysical":
		return n <= 1e9
	case "cascadeOverlap":
		return n <= 3
	case "chaosWeave", "defensiveStyle":
		if n < 1 || n > 4 || field.key == "defensiveStyle" && n > 3 {
			return false
		}
		e.Conditions[fmt.Sprintf("%s%d", field.key, int(n))] = true
	case "elementalStormLevel", "expressionLevel":
		return n >= 1 && n <= 40
	case "implantedAttribute":
		return n >= 1 && n <= 3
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
	valid := readEncounterFields(m, r, &e)
	if manual := r.Modifiers.Resolve("HitChance", nil); manual.Known {
		e.HitChance = &manual.Base
	}
	e.Conditions.Expand()
	setWeaponConditions(e.Conditions, c.held(m, "Weapon 1"))
	off := native.Conditions{}
	second := c.held(m, "Weapon 2")
	setWeaponConditions(off, second)
	e.Conditions["holdingShield"] = !second.unverified && strings.Contains(second.definition.ID, "/Shields/")
	e.Conditions["withinThreeMetres"] = e.Distance <= 3
	e.Conditions["withinTwoMetres"] = e.Distance <= 2
	e.Conditions["dualWielding"] = e.Conditions["oneHanded"] && off["oneHanded"]
	e.Conditions["martialWeapon"] = e.Conditions["meleeWeapon"] || e.Conditions["bow"] || e.Conditions["crossbow"] || off["meleeWeapon"]
	initialConditions(m, e.Conditions)
	e.AddConditions(&r.Modifiers)
	return e, valid
}

func readEncounterFields(m build.Model, r *calculation.Result, e *native.Encounter) bool {
	valid := true
	for _, field := range encounterFields {
		value := m.Config[field.key].Value
		if value != "" && !readField(e, field, value) {
			warn(r, "config."+field.key, "Проверьте поле «"+field.name+"». Оценка боя недоступна.")
			valid = false
		}
	}
	if e.EnemyLevel == 0 && m.Config["areaLevel"].Value != "" {
		field := encounterField{key: "enemyLevel"}
		valid = readField(e, field, m.Config["areaLevel"].Value) && valid
	}
	if e.EnemyLevel == 0 && valid {
		e.EnemyLevel = profileLevel(m)
	}
	return valid
}

// Сопоставляем ID активного оружия. Само название предмета или выбранное
// умение не подтверждают, какой предмет сейчас в руке.
func setWeaponConditions(flags native.Conditions, main equipment) {
	if main.unverified || main.definition.ID == "" {
		return
	}
	id := main.definition.ID
	flags["spear"] = strings.Contains(id, "/Spears/")
	flags["sword"] = strings.Contains(id, "HandSwords/")
	flags["axe"] = strings.Contains(id, "HandAxes/")
	flags["flail"] = strings.Contains(id, "/Flails/")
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
