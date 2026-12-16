package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

type atmosphericMana struct {
	threshold, duration, expires, activations, saved float64
}

// При входе в бой с малым запасом маны перехода через порог ещё не было.
func (a *atmosphericMana) crossing(before, after, now float64) {
	if a.duration > 0 && before > a.threshold && after <= a.threshold {
		a.expires = now + a.duration
		a.activations++
	}
}

func (f *fight) manaPrice(g *damageGroup) float64 {
	if f.mysticSpell(g) {
		return 0
	}
	cost := g.damage.Stats["ManaCost"]
	if f.now+timeEpsilon >= f.air.expires || cost <= f.mana.current+timeEpsilon {
		return cost
	}
	if !g.minion && (g.automatic || clientmeta.IsSpell(g.id)) {
		return 0
	}
	return cost
}

func (f *fight) payMana(g *damageGroup, amount float64) {
	g.mysticMore = 0
	if f.mysticSpell(g) {
		f.payShield(g)
		return
	}
	before := f.mana.current
	f.mana.spend(amount)
	f.air.saved += g.damage.Stats["ManaCost"] - amount
	f.air.crossing(before, f.mana.current, f.now)
}

func (a atmosphericMana) report(s map[string]float64) {
	if a.duration <= 0 {
		return
	}
	s["AtmosphericManaActivations"] = a.activations
	s["AtmosphericManaSaved"] = a.saved
}

const healingRunes = "SupportHealingRunesPlayer"

func healingSupport(m build.Model, r *calculation.Result, p clientmeta.Part, source string) bool {
	s := r.Stats
	every := p.Stats["support_healing_runes_healing_pulse_interval_ms"] / 1000
	pct := p.Stats["support_healing_runes_maximum_ward_spent_per_pulse_%"]
	healing := p.Stats["support_healing_runes_healing_per_ward_spent_%"]
	if every <= 0 || pct <= 0 || healing <= 0 || len(p.Stats) != 3 || len(p.Flags)+len(p.Values) > 0 {
		return false
	}
	s["HealingRunesInterval"] = every
	s["HealingRunesWardPct"] = pct
	s["HealingRunesHealPct"] = healing
	s["HealingRunesAllies"] = configured(m, "injuredAllies", 0)
	assumption(r, source, "Для исцеления укажите число раненых союзников рядом. Они остаются ранеными весь бой. Показан объём исцеления до ограничения запасом здоровья союзников.")
	return true
}

type runePulses struct {
	next, interval, allies, limit, ratio, spent, healed float64
}

func (f *fight) prepareRunes(s map[string]float64) {
	every := s["HealingRunesInterval"]
	if every <= 0 || s["HealingRunesAllies"] <= 0 {
		return
	}
	v := &f.chainState
	v.capacity, v.regen = s["MaxRunicWard"], s["RunicWardRegen"]
	v.ward = v.capacity
	f.runes = runePulses{next: every, interval: every, allies: s["HealingRunesAllies"], limit: v.capacity * s["HealingRunesWardPct"] / 100, ratio: s["HealingRunesHealPct"] / 100}
}

func (f *fight) healAllies() {
	h := &f.runes
	if h.interval <= 0 || f.now+timeEpsilon < h.next {
		return
	}
	h.next += h.interval
	amount := min(h.limit, *f.chainState.pool(f))
	if amount > 0 && f.spendSequenceWard(amount) {
		h.spent += amount
		h.healed += amount * h.ratio
	}
}

func (h runePulses) report(s map[string]float64) {
	if h.allies <= 0 {
		return
	}
	s["HealingRunesWardSpent"] = h.spent
	s["HealingRunesTotal"] = h.healed
	s["HealingRunesPerAlly"] = h.healed / h.allies
}

// Вход в присутствие — одно событие, пребывание не обновляет эффект.
// Для общего расчёта берём долю времени при равномерных попаданиях.
func declaration(m build.Model, r *calculation.Result, duration float64, source string) {
	s := r.Stats
	if !withinPresence(m, r) || s["DeclarationSeconds"] > 0 {
		return
	}
	if m.Config["intimidated"].Value == "true" && r.Modifiers.Resolve("IntimidateChance", nil).Base > 0 {
		return
	}
	seconds := configured(m, "rotationSeconds", 10)
	if seconds <= 0 {
		return
	}
	duration = min(seconds, duration)
	pct := r.Modifiers.Resolve("IntimidateEffect", nil).Apply(10, modifier.Exact) * duration / seconds
	s["DeclarationSeconds"] = duration
	s["DeclarationMeanPct"] = pct
	r.Modifiers.Add("TargetTaken", modifier.Base, pct, source)
	r.Modifiers.Add("DamageTaken", modifier.Increase, -pct, source)
	assumption(r, source, "Противник входит в присутствие в начале боя один раз. Влияние Устрашения на наносимый и получаемый урон усреднено по длительности боя.")
}
