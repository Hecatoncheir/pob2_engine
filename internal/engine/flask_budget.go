package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Заряды общие для всех групп. Затраты умения обязательны, а поддержка
// усиливает только оплаченное применение пропорционально фактическому расходу.
type flaskBudget struct {
	life, lifeCap, manaCap        float64
	lifeRate, manaRate, lifeSpent float64
	lowManaRate                   float64
	lifeGained, manaGained        float64
}
type flaskUse struct {
	life, mana, lightning, bleed float64
	bleeds                       *native.BleedSeries
}

func (g *damageGroup) requiredCharges() float64 {
	if g.grenade != nil && g.bonus("GrenadeFlask") > 0 {
		return 10
	}
	return g.damage.Stats["FlaskThrowCost"]
}

func (f *fight) setupFlasks(r *calculation.Result, groups []*damageGroup) {
	s := r.Stats
	b := &f.flasks
	b.manaCap = s["ManaFlaskCapacity"]
	b.lifeCap = s["LifeFlaskCapacity"]
	b.life = b.lifeCap
	f.chargeFlask = b.manaCap
	b.manaRate = s["ManaFlaskChargesPerSecond"]
	b.lowManaRate = manaFlaskBonusRate(r.Modifiers)
	b.lifeRate = s["LifeFlaskChargesPerSecond"]
	for _, g := range groups {
		if g.damage.Stats["FlaskThrowCost"] > b.manaCap {
			warn(r, fmt.Sprintf("group.%d.flask", g.index), "Для броска смеси нужен флакон маны с известным запасом зарядов. Укажите строку расхода и вместимости на предмете.")
		}
		g.setupFlaskSupports(r, b)
		if g.damage.Stats["FlaskThrowCost"] > 0 && g.bonus("AggravateOnAttack") > 0 {
			g.flask.bleeds = &native.BleedSeries{}
		}
	}
}

func (g *damageGroup) setupFlaskSupports(r *calculation.Result, b *flaskBudget) {
	life, mana := g.bonus("ConsumeLifeFlaskPct"), g.bonus("ConsumeManaFlaskPct")
	if life+mana == 0 {
		return
	}
	source := fmt.Sprintf("group.%d.flaskSupport", g.index)
	if g.automatic || g.minion {
		warn(r, source, "Расход зарядов флакона поддержкой требует самостоятельного применения умения.")
		return
	}
	if life > 0 && b.lifeCap <= 0 || mana > 0 && b.manaCap <= 0 {
		warn(r, source, "Для поддержки нужна вместимость соответствующего флакона. Без неё дополнительный урон не рассчитывается.")
	}
	g.flask.life = math.Floor(b.lifeCap * life / 100)
	g.flask.mana = math.Floor(b.manaCap * mana / 100)
	if g.flask.life > 0 && g.drill == nil && (g.series == nil || g.series.blood == nil) {
		g.flask.bleeds = &native.BleedSeries{}
	}
	assumption(r, source, "В начале боя флаконы полные. Расход поддержки округляется вниз до целых зарядов и ограничен остатком после обязательных затрат. Без зарядов умение действует без бонуса.")
}

func (f *fight) spendFlasks(g *damageGroup, required float64) {
	b := &f.flasks
	cost := &g.flask
	if required+cost.life+cost.mana == 0 {
		return
	}
	used := min(cost.mana, math.Floor(max(0, f.chargeFlask-required)))
	f.chargeFlask -= required + used
	f.chargesSpent += required + used
	cost.lightning = used * g.bonus("LightningPerFlaskCharge")
	life := min(cost.life, math.Floor(b.life))
	b.life -= life
	b.lifeSpent += life
	cost.bleed = life * g.bonus("BleedPerFlaskCharge")
}

func manaFlaskBonusRate(mods modifier.List) float64 {
	rate := mods.Resolve("ManaFlaskBelowTen", nil).Base
	if rate <= 0 {
		return 0
	}
	return max(0, mods.Resolve("ManaFlaskGain", nil).Apply(rate, modifier.Exact))
}

// Проверяем порог в момент каждого дополнительного заряда. Обычное
// восстановление продолжается выше десяти. При совпадении моментов
// сначала начисляется обычный заряд, чтобы не выйти за порог.
func bonusFlaskCharges(from, to, current, regular, bonus float64) float64 {
	if bonus <= 0 || current >= 10 || to <= from {
		return 0
	}
	regular = max(0, regular)
	before := math.Floor(from*regular + timeEpsilon)
	first := math.Floor(from*bonus+timeEpsilon) + 1
	last := math.Floor(to*bonus + timeEpsilon)
	extra := 0.
	for tick := first; tick <= last && extra < 10; tick++ {
		normal := math.Floor(tick/bonus*regular+timeEpsilon) - before
		if current+extra+normal >= 10 {
			break
		}
		extra++
	}
	return extra
}

func (f *fight) refillFlasks(now float64) {
	b := &f.flasks
	gain := func(rate, remaining float64) float64 {
		if rate <= 0 || remaining <= 0 {
			return 0
		}
		ticks := math.Floor(now*rate+timeEpsilon) - math.Floor(f.now*rate+timeEpsilon)
		return min(remaining, max(0, ticks))
	}
	remaining := max(0, b.manaCap-f.chargeFlask)
	regular := gain(b.manaRate, remaining)
	bonus := bonusFlaskCharges(f.now, now, f.chargeFlask, b.manaRate, b.lowManaRate)
	mana := min(remaining, regular+bonus)
	life := gain(b.lifeRate, b.lifeCap-b.life)
	f.chargeFlask += mana
	b.manaGained += mana
	b.life += life
	b.lifeGained += life
}

func (b flaskBudget) report(s map[string]float64) {
	if b.lifeSpent > 0 {
		s["LifeFlaskChargesSpent"] = b.lifeSpent
		s["LifeFlaskChargesRemaining"] = b.life
		s["LifeFlaskChargesRecovered"] = b.lifeGained
	}
	if b.manaGained > 0 {
		s["ManaFlaskChargesRecovered"] = b.manaGained
	}
}
