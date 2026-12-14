package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

var supportStats = []struct{ key, stat, kind, label string }{
	{"maxPhysical", "DamageMax.physical", modifier.More, "Максимальный физический урон"},
	{"projectileVelocity", "ProjectileSpeed", modifier.Increase, "Скорость снарядов"},
	{"freezeGain", "FreezeBuildup", modifier.More, "Накопление заморозки"},
	{"freezeTime", "FreezeDuration", modifier.Increase, "Длительность заморозки"},
	{"areaMore", "SkillArea", modifier.More, "Множитель площади действия"},
	{"areaDamage", "Damage.area", modifier.More, "Урон по области"},
	{"commandRecovery", "CommandRecovery", modifier.Increase, "Восстановление команды"},
	{"commandDamage", "CommandDamage", modifier.More, "Урон команды"},
	{"breakMore", "ArmourBreak", modifier.More, "Больше разрушения брони, %"},
	{"breakCharge", "ArmourBreakCharge", modifier.Base, "Шанс заряда выносливости за единицу угрозы при полном разрушении брони, %"},
	{"consumeBreak", "ConsumeBreak", modifier.Base, "Больше урона при поглощении полного разрушения брони, %"},
	{"lightningLevel", "LightningMastery", modifier.Base, "Уровень камня молнии"},
	{"seals", "Seals", modifier.Base, "Максимум печатей"},
	{"sealInterval", "SealInterval", modifier.Base, "Интервал печатей от времени сотворения"},
	{"repeatDamage", "RepeatDamage", modifier.Base, "Урон повторов"},
	{"wetShock", "ShockDrenched", modifier.Base, "Гарантированный шок при промокании"},
	{"spreadShock", "ShockSpread", modifier.Base, "Шанс распространить шок"},
	{"shockExposure", "ShockExposure", modifier.Base, "Восприимчивость при шоке, с"},
	{"exposure", "ExposureEffect", modifier.Increase, "Эффект восприимчивости"},
	{"shockKill", "ShockKillES", modifier.Base, "Восстановление энергощита за убийство врага под шоком"},
	{"noElementalAilments", "CannotShock", modifier.Base, "Нет стихийных состояний"},
	{"noElementalAilments", "CannotIgnite", modifier.Base, "Нет поджога"},
	{"area", "SkillArea", modifier.Increase, "Площадь действия"},
	{"clarity", "Clarity", modifier.Base, "Скорость регенерации маны"},
	{"remnant", "RemnantEffect", modifier.Increase, "Эффект сгустков"},
	{"living", "LivingLimit", modifier.Base, "Максимум живых молний"},
	{"static", "StaticLimit", modifier.Base, "Максимум источников статического шока"},
	{"lifeLeechPerMyriad", "PhysicalLifeLeech", modifier.Base, "Похищение здоровья от физического урона атак"},
	{"manaLeechPerMyriad", "PhysicalManaLeech", modifier.Base, "Похищение маны от физического урона атак"},
	{"retainLifeLeech", "RetainLifeLeech", modifier.Base, "Похищение сохраняется при полном здоровье"},
	{"elementalManaLeech", "ElementalManaLeech", modifier.Base, "Похищение маны от стихийного урона вместо физического"},
	{"keepCharge", "KeepCharge", modifier.Base, "Шанс сохранить заряд"},
	{"extraCharge", "ExtraCharge", modifier.Base, "Шанс получить дополнительный заряд"},
	{"randomCharge", "RandomCharge", modifier.Base, "Шанс получить дополнительный случайный заряд"},
	{"doubleCharge", "DoubleCharge", modifier.Base, "Шанс удвоить эффект расхода зарядов"},
	{"heldChargeDamage", "HeldChargeDamage", modifier.Base, "Больше урона при наличии заряда"},
	{"noChargeSpend", "NoChargeSpend", modifier.Base, "Умение не расходует заряды"},
	{"stunCharge", "StunCharge", modifier.Base, "Шанс получить заряд выносливости за единицу силы при сильном оглушении"},
	{"minionDamage", "MinionDamage", modifier.More, "Множитель урона приспешников"},
	{"minionTaken", "MinionDamageTaken", modifier.More, "Изменение урона, получаемого приспешниками"},
	{"minionLevel", "MinionLevel", modifier.Base, "Уровень камня приспешников"},
	{"costMore", "SkillCost", modifier.More, "Изменение затрат умения"},
	{"lifeInstead", "LifeInstead", modifier.Base, "Доля затрат маны, оплачиваемая здоровьем"},
	{"lifeCostMore", "SkillLifeCost", modifier.More, "Изменение затрат здоровья"},
	{"energy", "EnergyGain", modifier.Increase, "Получение энергии"},
	{"capacity", "EnergyCapacity", modifier.Increase, "Максимум энергии"},
	{"refundHalf", "RefundHalf", modifier.Base, "Шанс вернуть половину энергии"},
	{"cooldown", "CooldownRecovery", modifier.Increase, "Скорость перезарядки"},
	{"cast", "Speed.spell", modifier.Increase, "Скорость сотворения чар"},
	{"castMore", "Speed.spell", modifier.More, "Множитель скорости сотворения чар"},
	{"spellDamage", "Damage.spell", modifier.More, "Множитель урона чар"},
	{"attack", "Speed.attack", modifier.Increase, "Скорость атаки"},
	{"attackDamage", "Damage.attack", modifier.More, "Множитель урона атак"},
	{"elemental", "Damage.elemental", modifier.More, "Множитель стихийного урона"},
	{"noCrit", "CannotCrit", modifier.Base, "Критические попадания невозможны"},
	{"critBonus", "CritBonus", modifier.Increase, "Бонус критического урона"},
	{"critMore", "CritChance", modifier.More, "Множитель шанса критического удара"},
	{"bonusMore", "CritBonus", modifier.More, "Множитель бонуса критического урона"},
	{"penetration", "Penetration.elemental", modifier.Base, "Пробитие сопротивлений стихиям"},
	{"ignoreFire", "IgnoreFire", modifier.Base, "Попадания игнорируют сопротивление огню"},
	{"meleePhysical", "Damage.meleePhysical", modifier.More, "Физический урон в ближнем бою"},
	{"attackMore", "Speed.attack", modifier.More, "Множитель скорости атаки"},
	{"accuracy", "Accuracy", modifier.More, "Множитель меткости"},
	{"igniteChance", "IgniteChance", modifier.More, "Множитель шанса поджога"},
	{"igniteFaster", "IgniteFaster", modifier.Increase, "Ускорение урона от поджога"},
	{"shockChance", "ShockChance", modifier.More, "Множитель шанса шока"},
	{"shockDuration", "ShockDuration", modifier.Increase, "Длительность шока"},
	{"bleedChance", "BleedChance", modifier.Base, "Шанс кровотечения"},
	{"poisonChance", "PoisonChance", modifier.Base, "Шанс отравления"},
	{"hitDamage", "Damage.hit", modifier.More, "Урон от попаданий"},
	{"bleedMagnitude", "BleedMagnitude", modifier.More, "Сила кровотечения"},
	{"poisonMagnitude", "PoisonMagnitude", modifier.More, "Сила яда"},
	{"igniteMagnitude", "IgniteMagnitude", modifier.More, "Сила поджога"},
	{"poisonVsBleeding", "PoisonMagnitude", modifier.More, "Сила яда при кровотечении"},
	{"bloodlust", "Damage.meleePhysical", modifier.More, "Физический урон в ближнем бою при кровотечении"},
	{"noBleed", "CannotBleed", modifier.Base, "Кровотечение невозможно"},
	{"extraPoison", "ExtraPoison", modifier.Base, "Дополнительных отравлений"},
	{"poisonDuration", "PoisonDuration", modifier.More, "Множитель длительности яда"},
	{"igniteDuration", "IgniteDuration", modifier.Increase, "Длительность поджога"},
	{"dot", "Damage.dot", modifier.More, "Постепенный урон умения"},
	{"ailmentMagnitude", "DamagingMagnitude", modifier.More, "Сила наносящих урон состояний"},
	{"bothDurations", "DamagingDuration", modifier.More, "Длительность наносящих урон состояний"},
	{"bothDurations", "SkillDuration", modifier.More, "Длительность умения"},
	{"duration", "SkillDuration", modifier.More, "Длительность умения"},
	{"damage", "Damage", modifier.More, "Множитель урона"},
}

func (c *Calculator) family(id string) string {
	if key := c.rules[id].Family; key != "" {
		return key
	}
	return id
}

func (c *Calculator) addSupports(r *calculation.Result, index int, gems []build.Gem, bleeding bool) {
	used := map[string]bool{}
	mana, known := r.Stats["BaseManaCost"]
	for i, g := range gems[1:] {
		if !g.Enabled {
			continue
		}
		source := gemSource(index, i+2, g)
		warnQuality(r, g, source)
		rule, reason := c.supportRule(gems[0].ID, g.ID, used)
		if reason != "" {
			warn(r, source, g.Name+" ("+g.ID+"). "+reason)
			if r.Stats["LinkedLevel"] == 0 {
				known = false
			}
			continue
		}
		used[c.family(g.ID)] = true
		if rule.Effects["seals"] > 0 && gems[0].ID != orbID {
			warn(r, source, "Печати Высвобождения пока учитываются только у Сферы бурь.")
		}
		percent, ok := rule.Costs[g.Level]
		if !ok || percent <= 0 {
			known = false
			warn(r, source, "Неизвестен множитель затрат поддержки "+g.ID+".")
			continue
		}
		mana *= float64(percent) / 100
		r.Modifiers.Add("ManaCost", modifier.More, float64(percent)-100, source)
		if r.Stats["LinkedLevel"] > 0 && linkedSupport(r, g, source) {
			continue
		}
		if attackSupport(r, g, source, gems[0].ID) {
			continue
		}
		applySupport(r, source, g, rule, bleeding)
	}
	if known {
		mana = r.Modifiers.Resolve("SkillCost", nil).Apply(mana, modifier.Exact)
		life := mana * r.Modifiers.Resolve("LifeInstead", nil).Base / 100
		r.Stats["ManaCost"] = math.Floor(math.Nextafter(max(0, mana-life), math.Inf(1)))
		if life > 0 {
			r.Stats["LifeCost"] = r.Modifiers.Resolve("SkillLifeCost", nil).Apply(life, modifier.Floor)
		}
	}
}

func (c *Calculator) supportRule(active, id string, used map[string]bool) (clientmeta.Support, string) {
	rule, ok := c.rules[id]
	switch {
	case !ok:
		return rule, "Нет условий поддержки в таблицах клиента."
	case !rule.Matches(active):
		return rule, "Тип умения не соответствует требованиям поддержки."
	case used[c.family(id)]:
		return rule, "Повторная поддержка этой группы не учтена."
	default:
		return rule, ""
	}
}

func applySupport(r *calculation.Result, source string, g build.Gem, rule clientmeta.Support, bleeding bool) {
	if len(rule.Effects) == 0 {
		warn(r, source, "В оценке урона не учтён эффект поддержки "+g.ID+".")
		return
	}
	if rule.Effects["noElementalAilments"] > 0 {
		r.Stats["ElementalFocus"] = 1
	}
	for _, s := range supportStats {
		if !bleeding && (s.key == "poisonVsBleeding" || s.key == "bloodlust") {
			continue
		}
		if value, ok := rule.Effects[s.key]; ok {
			r.Modifiers.Add(s.stat, s.kind, supportValue(s.key, value), source)
		}
	}
}

func supportValue(key string, value float64) float64 {
	if key == "lifeLeechPerMyriad" || key == "manaLeechPerMyriad" {
		return rules.Number("leech_percent", value)
	}
	return value
}

func supportLabel(key string, value float64) string {
	switch key {
	case "extraPoison", "minionLevel", "living", "static", "shockExposure", "seals", "lightningLevel":
		return fmt.Sprintf(" %+g", value)
	case "noElementalAilments", "wetShock", "noCrit", "noBleed", "ignoreFire", "retainLifeLeech", "elementalManaLeech", "noChargeSpend":
		return ""
	default:
		return fmt.Sprintf(" %+g%%", supportValue(key, value))
	}
}

func supportLines(id string, level int) []string {
	rule, ok := clientmeta.SupportFor(id)
	if !ok {
		return nil
	}
	var lines []string
	if cost := rule.Costs[level]; cost > 0 {
		lines = append(lines, fmt.Sprintf("Множитель затрат — %d%%", cost))
	}
	for _, s := range supportStats {
		value, ok := rule.Effects[s.key]
		if !ok {
			continue
		}
		label := s.label + supportLabel(s.key, value)
		lines = append(lines, label)
	}
	return lines
}
