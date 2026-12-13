package engine

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type offenceField struct {
	key, name, kind string
	low, high       float64
}

var offenceFields = []offenceField{
	{"lifeLeechPct", "Дополнительное похищение здоровья от урона попаданий, %", "float", 0, 100},
	{"manaLeechPct", "Дополнительное похищение маны от урона попаданий, %", "float", 0, 100},
	{"enemyLeechResistance", "Сопротивление цели похищению, %", "float", 0, 100},
	{"powerCharges", "Заряды энергии в начале боя", "integer", 0, 100},
	{"frenzyCharges", "Заряды ярости в начале боя", "integer", 0, 100},
	{"enduranceCharges", "Заряды выносливости в начале боя", "integer", 0, 100},
	{"powerChargeRate", "Получение зарядов энергии из других источников в секунду", "float", 0, 100},
	{"frenzyChargeRate", "Получение зарядов ярости из других источников в секунду", "float", 0, 100},
	{"enduranceChargeRate", "Получение зарядов выносливости из других источников в секунду", "float", 0, 100},
	{"enduranceSpendRate", "Расход зарядов выносливости на другие умения в секунду", "float", 0, 100},
	{"enemyPrimedForStun", "Цель подготовлена к сильному оглушению", "check", 0, 1},
	{"enemyRare", "Редкая цель", "check", 0, 1},
	{"enemyUnique", "Уникальная цель", "check", 0, 1},
	{"minionSpecial", "Особые атаки и команды скелетов", "check", 0, 1},
	{"detonateGas", "Взрывать газовое облако сразу после выстрела", "check", 0, 1},
	{"rotationSeconds", "Длительность боя для расчёта затрат, с", "float", 1, 120},
	{"initialMana", "Мана в начале боя", "float", 0, 1e9},
	{"initialLife", "Здоровье в начале боя", "float", 1, 1e9},
	{"minionCount", "Число приспешников на умение", "integer", 1, 100},
	{"minionLevel", "Уровень призванных существ", "integer", 1, 100},
	{"minionBaseHit", "Базовый физический урон одного приспешника", "float", 0, 1e9},
	{"minionCritChance", "Базовый шанс критического удара приспешника, %", "float", 0, 100},
	{"empoweredZombies", "Число усиленных зомби среди призванных", "integer", 0, 10},
	{"enemyPower", "Сила противника для получения энергии", "float", 0, 1000},
	{"triggerEnergyRate", "Базовая энергия в секунду вместо расчёта по событиям", "float", 0, 1e6},
	{"freezeThreshold", "Урон холодом до заморозки цели", "float", 1, 1e12},
	{"freezeRate", "Заморозок в секунду вместо расчёта по порогу", "float", 0, 100},
	{"blockRate", "Блокирований в секунду", "float", 0, 100},
	{"channelUptime", "Доля времени поддержания умения, %", "float", 0, 100},
	{"enemyFireResist", "Сопротивление цели огню, %", "float", -100, 100},
	{"enemyColdResist", "Сопротивление цели холоду, %", "float", -100, 100},
	{"enemyLightningResist", "Сопротивление цели молнии, %", "float", -100, 100},
	{"enemyChaosResist", "Сопротивление цели хаосу, %", "float", -100, 100},
	{"enemyPhysicalReduction", "Снижение физического урона от попаданий по цели, %", "float", 0, 100},
	{"enemyAilmentThreshold", "Порог состояний цели", "float", 1, 1e12},
	{"hitsPerUse", "Среднее число попыток попадания за применение", "float", 1, 100},
	{"witheredStacks", "Число эффектов истощения на цели", "integer", 0, clientmeta.Ailments().WitherLimit},
	{"igniteChance", "Итоговый шанс поджога при попадании, %", "float", 0, 100},
	{"shockChance", "Итоговый шанс шока при попадании, %", "float", 0, 100},
	{"poisonChance", "Итоговый шанс отравления при попадании, %", "float", 0, 100},
	{"bleedChance", "Итоговый шанс кровотечения при попадании, %", "float", 0, 100},
	{"enemyMoving", "Цель движется", "check", 0, 1},
	{"aggravatedBleeding", "Кровотечение усугублено", "check", 0, 1},
	{"enemyShocked", "На цель уже действует базовый шок", "check", 0, 1},
	{"piercedEnemy", "Снаряд уже пронзил противника", "check", 0, 1},
}

func isOffenceField(key string) bool {
	return slices.ContainsFunc(offenceFields, func(f offenceField) bool { return f.key == key })
}

func (f offenceField) parse(text string) (float64, bool) {
	if f.kind == "check" {
		if text == "true" {
			return 1, true
		}
		return 0, text == "false"
	}
	v, ok := parseNumber(text)
	return v, ok && v >= f.low && v <= f.high && (f.kind != "integer" || math.Trunc(v) == v)
}

func damageTarget(m build.Model, r *calculation.Result) (native.Target, bool) {
	v := map[string]float64{}
	valid := true
	for _, f := range offenceFields {
		text := m.Config[f.key].Value
		if text == "" {
			continue
		}
		n, ok := f.parse(text)
		if !ok {
			warn(r, "config."+f.key, "Некорректное условие «"+f.name+"». Итоговый DPS недоступен.")
			valid = false
		}
		v[f.key] = n
	}
	t := native.Target{
		Resist: map[string]float64{"Physical": v["enemyPhysicalReduction"], "Fire": v["enemyFireResist"], "Cold": v["enemyColdResist"], "Lightning": v["enemyLightningResist"], "Chaos": v["enemyChaosResist"]},
		Chance: map[string]float64{}, Threshold: v["enemyAilmentThreshold"], Withered: v["witheredStacks"], HitsPerUse: max(1, v["hitsPerUse"]),
		Moving: v["enemyMoving"] == 1, Aggravated: v["aggravatedBleeding"] == 1, Shocked: v["enemyShocked"] == 1,
	}
	for _, name := range []string{"Bleed", "Poison", "Ignite", "Shock"} {
		if n, ok := v[strings.ToLower(name)+"Chance"]; ok {
			t.Chance[name] = n
		}
	}
	return t, valid
}

var qualityEffects = map[string]struct{ stat, kind string }{
	"projectileSpeed": {"ProjectileSpeed", modifier.Increase},
	"attackSpeed":     {"Speed.attack", modifier.Increase},
	"critMore":        {"CritChance", modifier.More},
	"shockChance":     {"ShockChance", modifier.More},
	"coldPenetration": {"Penetration.cold", modifier.Base},
	"durationMs":      {"DurationMs", modifier.Base},
	"durationPct":     {"SkillDuration", modifier.Increase},
	"pierced":         {"Damage.hit", modifier.More},
}

func applySkillStats(r *calculation.Result, g build.Gem, source string, pierced bool) {
	if g.StatSet > 1 {
		warnQuality(r, g, source)
		return
	}
	v := clientmeta.Offence(g.ID)
	if v.ShockMagnitude != 0 {
		r.Modifiers.Add("ShockMagnitude", modifier.Increase, v.ShockMagnitude, source)
	}
	if v.ShockChance != 0 {
		r.Modifiers.Add("ShockChance", modifier.More, v.ShockChance, source)
	}
	if v.IgniteMagnitude != 0 {
		r.Modifiers.Add("IgniteMagnitude", modifier.More, v.IgniteMagnitude, source)
	}
	if g.Quality == 0 {
		return
	}
	if len(v.Quality) == 0 {
		warnQuality(r, g, source)
		return
	}
	for _, key := range slices.Sorted(maps.Keys(v.Quality)) {
		amount := float64(g.Quality) * v.Quality[key] / 1000
		r.Stats["Quality"+strings.ToUpper(key[:1])+key[1:]] = amount
		effect, ok := qualityEffects[key]
		if ok && (key != "pierced" || pierced) {
			r.Modifiers.Add(effect.stat, effect.kind, amount, source+".quality")
		}
	}
}

func warnThreshold(r *calculation.Result, s map[string]float64, t native.Target, group int) {
	if t.Threshold > 0 {
		return
	}
	_, ignite := t.Chance["Ignite"]
	_, shock := t.Chance["Shock"]
	if s["FireAverage"] > 0 && !ignite || s["LightningAverage"] > 0 && !shock && !t.Shocked {
		warn(r, fmt.Sprintf("gem.%d.threshold", group), "Для оценки поджога или шока укажите порог состояний цели либо итоговый шанс. Без этих данных вклад состояния от величины попадания не учтён.")
	}
}
