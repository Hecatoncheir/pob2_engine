package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func chosenPassives(m build.Model, r *calculation.Result) {
	s := r.Stats
	if radius := r.Modifiers.Resolve("EntwinedRadius", nil).Base; radius > 0 {
		s["EntwinedRadius"] = radius
		assumption(r, "tree.32905", "Для очень большого радиуса принято значение 1500 из PassiveJewelRadii. Границу области нужно проверить в игре.")
	}
	if s["AggravateOnAttack"] > 0 {
		assumption(r, "tree.1718", "Усугубление кровотечения оценено по средней частоте последующих попаданий той же атаки.")
	}
	if s["CultureChoice"] > 0 {
		cultureChoice(m, r)
	}
	if s["Unravelling"] > 0 {
		assumption(r, "tree.3781", "Случайная смена состояния раз в две секунды оценена по равным долям времени. Вклад хаоса в каждое состояние усреднён.")
	}
	if s["RageWhenHit"] > 0 || r.Modifiers.Resolve("RageOnKill", nil).Known || r.Modifiers.Resolve("RageOnTotem", nil).Known || r.Modifiers.Resolve("HumanRageHeal", nil).Known || r.Modifiers.Resolve("LifeFlaskRage", nil).Known || s["RageDeferral"] > 0 || s["RageCost"] > 0 || r.Modifiers.Resolve("UsesRage", nil).Known || r.Modifiers.Resolve("RageEffect", nil).Known || r.Modifiers.Resolve("RageKeystone", nil).Known {
		rageStats(m, r)
	}
	if s["FreshDeflect"] > 0 {
		deflectStyle(m, r)
	}
}

func cultureChoice(m build.Model, r *calculation.Result) {
	nodes, _ := activeNodes(m)
	for _, id := range []int{1718, 37, 49874} {
		if slices.Contains(nodes, id) {
			r.Stats["SelectedCulture"] = float64(id)
			return
		}
	}
	diagnostic(r, "missing", "tree.34566", "Выберите в дереве один из трёх вариантов артефактов — ваал, маракет или каруи.")
}

func rageStats(m build.Model, r *calculation.Result) {
	s := r.Stats
	cap := max(0, 30+s["MaxRageBonus"])
	keystone := r.Modifiers.Resolve("RageKeystone", nil).Known
	if keystone {
		cap *= 2
	}
	current := min(cap, max(0, configured(m, "currentRage", 0)))
	if m.Config["currentRage"].Value == "" {
		missing(r, "currentRage", "Укажите начальную ярость. До выбора расчёт начинается без ярости.")
	}
	scale := 1.
	if s["RageDeferral"] > 0 {
		s["DeferredLifePct"] = min(50, current*.5)
		s["DeferredLifeSeconds"] = 4
		scale = .7
	}
	if keystone {
		s["MaximumRage"], s["InitialRage"] = cap, current
		s["RageRegenPerSecond"] = math.Floor(configured(m, "rageSpent", 0) / 4)
		return
	}
	scale *= r.Modifiers.Resolve("RageEffect", nil).Apply(1, modifier.Exact)
	r.Modifiers.Add("Damage.attack", modifier.More, math.Floor(current)*scale, "tree.rage")
	s["MaximumRage"], s["InitialRage"] = cap, current
	if s["RageCost"] <= 0 && r.Modifiers.Resolve("RageRegenRate", nil).Base == 0 {
		return
	}
	regen := r.Modifiers.Resolve("RageRegenRate", nil)
	if r.Modifiers.Resolve("ManaToRageRegen", nil).Known {
		regen.Increased += r.Modifiers.Resolve("ManaRegenRate", nil).Increased
	}
	s["MaximumRage"], s["InitialRage"] = cap, current
	s["RageRegenPerSecond"] = max(0, regen.Apply(cap*r.Modifiers.Resolve("RageRegenPct", nil).Base/100, modifier.Exact))
}

func deflectStyle(m build.Model, r *calculation.Result) {
	recent := m.Config["deflectedRecently"].Value
	if recent == "" {
		missing(r, "deflectedRecently", "Укажите, отклонял ли герой удар за последние четыре секунды.")
		return
	}
	if m.Config["heavyStunned"].Value == "true" {
		return
	}
	if recent == "false" {
		r.Stats["FrenzyOnDeflect"] = 1
	}
	interval := configured(m, "incomingInterval", 0)
	if interval < 0.1 || interval > 120 {
		return
	}
	// Считаем только гарантированные отклонения прошедших ударов.
	period := math.Ceil((4-timeEpsilon)/interval) * interval
	first := interval
	if recent == "true" {
		first = period
	}
	r.Stats["StyleFirstDeflect"], r.Stats["StyleDeflectPeriod"] = first, period
	assumption(r, "tree.57008", "В серии учтены гарантированные отклонения с интервалом не менее четырёх секунд. Предыдущее недавнее отклонение принято за начало боя, случайные отклонения внутри серии не моделируются.")
}
