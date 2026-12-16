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
	"WeaverTrapThrowPlayer":             {"SupportWeaverTrapPlayer", "", "weaver"},
}

// Действие может дать урон и всё ещё иметь неподдерживаемые эффекты.
// Эти ограничения не снимаются по одному факту ненулевого DPS.
var reactionLimits = map[string]string{
	"pounce":     "Рассчитан прыжок. Отдельная метка и прыжки волков не включены в урон.",
	"powder":     "Взрыв запускается при уклонении. Ослепление и принудительный взрыв соседних гранат не рассчитаны.",
	"mark":       "Взрыв по отмеченной цели учитывает заданное время оглушения. Накопление от кровопотери и срабатывание при смерти не рассчитаны.",
	"ancestral":  "Учтены начальная слава, шаги и извержения. Усиление исходного удара и получение славы от поджога не рассчитаны.",
	"arrows":     "Рассчитаны осколки. Преобразование урона исходной атаки и сброс перезарядки зарядом ярости не рассчитаны.",
	"stars":      "Для расчёта времени действия звёзд нужен интервал наблюдения. При достаточной мане считается одно применение до конца боя.",
	"apocalypse": "Стихии чередуются с одинаковым весом. Слава учитывается по начальному запасу.",
	"prey":       "Кинжал требует убийства добычи в заданное время. Исцеление и цепь между другими целями не рассчитаны.",
	"wind":       "Учитывается пересечение вихря в области установленного знамени. Усиления союзников не рассчитаны.",
	"stoneBurst": "Учитывается разрушение камней кличем рядом с установленным знаменем. Усиления союзников не рассчитаны.",
	"pool":       "Урон кровавой земли учитывается на одной цели во время действия знамени. Защита союзников не рассчитана.",
	"rune":       "Урон руны учитывается при приближении цели. Накопление электризации и усиления союзников не рассчитаны.",
	"ngamahu":    "Духи срабатывают от попаданий усиленных чар огня. Покрытие пеплом не применяется к остальным умениям.",
	"solerai":    "Духи произносят чары по одной цели в пределах досягаемости. Поджог от отдельных духов не суммируется.",
	"nightmare":  "Превращённые тени атакуют одну цель. Учитывается начальная слава. Расход тьмы не рассчитан.",
	"counter":    "Ответ тени учитывается при ближайшем входящем ударе. Накопление оглушения и скрытность не рассчитаны.",
	"weaver":     "Учитываются готовые вложенные ловушки по порядку гнёзд. Дополнительные броски требуют отдельной проверки.",
}

func (q sequence) describeReaction(r *calculation.Result, source, kind string) {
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
	armed, contact, boosted, stunned                                              bool
	remaining, ready, objects, events, travel, shades, nearby, interval, deadline float64
	spirits                                                                       []float64
}

func (a *actionSeries) prepareReaction(m build.Model, r *calculation.Result) bool {
	if rule, ok := reactionRules[a.Root.ID]; ok {
		a.kind = rule.kind
	}
	if _, ok := reactionLimits[a.kind]; !ok {
		return false
	}
	v := &reactionState{
		boosted: m.Config["ancestralFireSpell"].Value == "true", stunned: m.Config["heavyStunned"].Value == "true",
		nearby: max(0, configured(m, "nearbyEnemies", 0)), shades: 1 + math.Floor(max(0, configured(m, "nightmareShades", 0))),
		travel: max(0, configured(m, "stepsPerSecond", 0))}
	a.reaction = v
	a.gated = true
	a.required = a.root("active_skill_requires_X_glory")
	a.glory = min(a.required, max(0, configured(m, "initialGlory", 0)))
	a.duration = max(a.duration, a.root("base_osm_duration")/1000)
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
	case "mark":
		a.delay = configured(m, "enemyHeavyStunSeconds", 0)
	case "arrows":
		a.delay = a.child("base_skill_detonation_time") / 1000
	case "ancestral":
		if v.travel > 0 {
			v.interval = a.root("ancestral_cry_triggers_shockwave_every_X_units_travelled") / v.travel
		}
	case "nightmare":
		v.interval = max(.05, 1/max(.01, a.owner.damage.Stats["WeaponSpeed"]))
	}
}

func (a *actionSeries) reactionReady(f *fight) float64 {
	if a.required > 0 {
		return a.gloryReady(f)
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
}

func (a *actionSeries) react(f *fight, part int, at, weight float64) {
	if part >= len(a.hits) || at > f.seconds+timeEpsilon || weight <= 0 {
		return
	}
	a.reaction.events += weight
	a.attack(f, part, at, weight)
}
