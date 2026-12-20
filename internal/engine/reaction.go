package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
)

var reactionRules = map[string]sequenceRule{
	"BlackPowderBlitzReservationPlayer": {"BlackPowderBlitzPlayer", "", "powder"},
	"BloodhoundsMarkPlayer":             {"BloodhoundsMarkExplosionPlayer", "", "mark"},
	"TheStarsAnswerPlayer":              {"TheStarsAnswerCometPlayer", "", "stars"},
	"ApocalypsePlayer":                  {"ApocalypseColdPlayer", "", "apocalypse"},
	"CulturalBannerVaalPlayer":          {"CulturalBannerVaalBloodPoolPlayer", "", "pool"},
	"CulturalBannerKalguurPlayer":       {"CulturalBannerKalguurRunePlayer", "", "rune"},
	"SummonSpiritOfNgamahuPlayer":       {"SpiritOfNgamahuSpell", "", "ngamahu"},
	"SpiritsOfSoleraiPlayer":            {"SpiritsOfSoleraiSpell", "", "solerai"},
	"MetaMortarCannonPlayer":            {"SupportMortarCannonPlayer", "", "mortar"},
	"WeaverTrapThrowPlayer":             {"SupportWeaverTrapPlayer", "", "weaver"},
}

// Действие может дать урон и всё ещё иметь неподдерживаемые эффекты.
// Эти ограничения не снимаются по одному факту ненулевого DPS.
var reactionLimits = map[string]string{
	"pounce": "Рассчитан прыжок. Отдельная метка и прыжки волков не включены в урон.",
}

var reactionModels = map[string]string{
	"rune":       "Руны срабатывают через время взведения и задержку взрыва. Учитываются электризация цели, защита героя и дополнительный урон молнией от усиления.",
	"pool":       "Кровавая земля наносит урон до конца действия знамени. Герой получает усиление при входе на каждую новую область. Доля урона от попаданий переносится на четыре секунды.",
	"stoneBurst": "Клич разрушает накопленные камни рядом со знаменем. Броня от усиления рассчитана по предметам героя. Для других союзников экипировка не задана.",
	"wind":       "При пересечении вихря учитывается его схлопывание. При пересечении считаем ослепление на 4 с и замедление на время вторичного интервала. Усиление зависит от базового уклонения предметов.",
	"mark":       "Метка учитывает ожидаемый урон сильнейшего кровотечения и дополнительный физический урон со временем. Тяжёлое оглушение или гибель цели расходует метку. Накопление ограничено заданной потерей здоровья цели.",
	"stars":      "Падение звёзд длится в течение заданного времени наблюдения после активации. Если оно не задано, цель остаётся в области до конца боя.",
	"solerai":    "Духи направляют чары на одну цель. Учитывается усиление воспламеняемости каждого попадания. Одновременные поджоги подчиняются общему пределу.",
	"ngamahu":    "Дух появляется один раз за применение усиленных чар огня при попадании. Считаем, что цель находится в пределах досягаемости. Пепел действует четыре секунды.",
	"weaver":     "Ловушки бросаются в порядке гнёзд. При нехватке применений бросок получает следующая готовая ловушка. Лимит активных ловушек общий.",
	"prey":       "Время убийства задаётся от выбора добычи. В урон по одной цели входит один переход кинжала. Остальные переходы между отмеченными целями показаны отдельно.",
	"apocalypse": "Слава пополняется при попадании стихией с учётом силы цели. Стихии чередуются с одинаковым весом.",
	"arrows":     "Число усилений ограничивает применения, а не попадания. Осколки попадают в одну цель с заданным перекрытием.",
	"ancestral":  "Клич усиливает удары и мощные удары. Две копии бьют ту же цель. Дополнительные противники учитываются отдельно от урона по одной цели.",
	"powder":     "Ослепление и поджог приходятся на начало прыжка. Для подрыва все уже брошенные гранаты считаются в области взрыва.",
	"nightmare":  "Тени сражаются рядом с одной целью. Усиление от каждой траты мрака действует отдельно. Темп ударов зависит от оружия.",
	"counter":    "Подмена рассчитана для ближайшей цели. Накопление оглушения учитывает ожидаемый урон и уклонение. Дальность зависит от типа входящего удара.",
}

func (q sequence) describeReaction(r *calculation.Result, source, kind string) {
	if text := reactionModels[kind]; text != "" {
		assumption(r, source, text)
	}
	if msg := reactionLimits[kind]; msg != "" {
		warn(r, source, msg)
	}
}

func prepareReaction(r *calculation.Result, g build.Gem, source string) bool {
	q, ok := sequenceOf(g)
	rule, found := reactionRules[q.Root.ID]
	if !ok || !found || q.Linked[0].ID != rule.child {
		return false
	}
	q.describe(r)
	q.describeReaction(r, source, rule.kind)
	s := r.Stats
	s["SequenceReady"] = 1
	t := q.Root.Timing(q.level)
	s["Speed"] = 1 / max(.05, t.Cast)
	if cd := q.Root.Cooldown[q.level]; cd[1] > 0 {
		s["BaseCooldown"] = float64(cd[1]) / 1000
	}
	if cost := max(t.Cost["Mana"], q.root("mana_required_to_activate_skill")); cost > 0 {
		s["BaseManaCost"] = cost
		setSupportedCost(r, r.Modifiers.Resolve("ManaCost", nil).Apply(cost, modifier.Exact))
	}
	return true
}

type reactionState struct {
	blood                                                                         bloodMark
	triggered                                                                     *damageGroup
	triggerUse                                                                    float64
	counter                                                                       activeGuardState
	initialShades                                                                 float64
	armed, contact, boosted, stunned                                              bool
	remaining, ready, objects, events, travel, shades, nearby, interval, deadline float64
	spirits                                                                       []float64
}

func (a *actionSeries) prepareReaction(m build.Model, r *calculation.Result) bool {
	if rule, ok := reactionRules[a.Root.ID]; ok {
		a.kind = rule.kind
	}
	if reactionLimits[a.kind] == "" && reactionModels[a.kind] == "" {
		return false
	}
	v := &reactionState{
		boosted: m.Config["ancestralFireSpell"].Value == "true", stunned: m.Config["heavyStunned"].Value == "true",
		nearby: max(0, configured(m, "nearbyEnemies", 0)), initialShades: math.Floor(max(0, configured(m, "nightmareShades", 0))),
		travel: max(0, configured(m, "stepsPerSecond", 0))}
	a.reaction = v
	a.gated = true
	a.required = a.root("active_skill_requires_X_glory")
	a.glory = min(a.required, max(0, configured(m, "initialGlory", 0)))
	a.duration = max(a.duration, a.root("base_osm_duration")/1000)
	if a.kind == "stars" {
		v.deadline = configured(m, "starObservationSeconds", 0)
	}
	a.reactionTiming(m)
	a.reactionParts()
	return true
}

func (a *actionSeries) reactionTiming(m build.Model) {
	v := a.reaction
	switch a.kind {
	case "powder":
		a.passiveOnly = true
		if n := configured(m, "dodgeRollsPerSecond", 0); n > 0 {
			a.period = 1 / min(n, 10)
			a.next = a.period
		}
	case "solerai", "ngamahu", "pool", "wind", "stoneBurst", "rune":
		a.passiveOnly = true
		v.contact = m.Config[map[string]string{"wind": "bannerCrossed", "rune": "runeContact"}[a.kind]].Value == "true"
	case "prey":
		a.delay = configured(m, "preyKillSeconds", 0)
		v.nearby = configured(m, "nearbyEnemies", 1)
	case "mark":
		a.delay = configured(m, "enemyHeavyStunSeconds", 0)
		v.blood.death = configured(m, "markDeathSeconds", 0)
		v.blood.external = configured(m, "markedPhysicalDot", 0)
		v.blood.limit = configured(m, "markedMissingLife", math.Inf(1))
	case "arrows":
		a.delay = a.child("base_skill_detonation_time") / 1000
	case "ancestral":
		if v.travel > 0 {
			v.interval = a.root("ancestral_cry_triggers_shockwave_every_X_units_travelled") / v.travel
		}
	case "nightmare":
		a.nightmareTiming()
	case "counter":
		a.prepareCounter(m)
	}
}

func (a *actionSeries) reactionReady(f *fight) float64 {
	if a.required > 0 {
		return a.gloryReady(f)
	}
	if a.kind == "arrows" && a.remaining > 0 && f.now < a.expires {
		return a.expires
	}
	if a.kind == "counter" && a.reaction.counter.stunnedUntil > f.now {
		return a.reaction.counter.stunnedUntil
	}
	if a.kind == "counter" && a.reaction.armed {
		if f.defence != nil && f.defence.next > f.now+timeEpsilon {
			return f.defence.next
		}
		return f.seconds
	}
	return f.now
}

func (a *actionSeries) reportReaction(s map[string]float64, key string) {
	if a.reaction == nil {
		return
	}
	s[key+"RelatedEvents"] = a.reaction.events
	s[key+"RelatedObjects"] = a.reaction.objects
	if a.kind == "arrows" {
		s[key+"EmpoweredArrows"] = a.empowered
	}
}

func (a *actionSeries) react(f *fight, part int, at, weight float64) {
	if part >= len(a.hits) || at > f.seconds+timeEpsilon || weight <= 0 {
		return
	}
	a.reaction.events += weight
	a.attack(f, part, at, weight)
}
