package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Клиент GGG, gem_stat_descriptions, support_measured_speed_maximum_stacks.
// Для текущей атаки считаются только предыдущие применения за четыре секунды.
type cadence struct {
	recent             []float64
	until, peak, locks float64
}

func (c *cadence) apply(g *damageGroup, now float64) {
	limit := int(g.bonus("CadenceLimit"))
	if limit == 0 {
		return
	}
	for len(c.recent) > 0 && c.recent[0]+4 <= now+timeEpsilon {
		c.recent = c.recent[1:]
	}
	bonus := float64(len(c.recent)) * g.bonus("CadenceSpeed")
	g.support.faster += bonus * (1 + g.support.faster/100)
	c.peak = max(c.peak, bonus)
	c.recent = append(c.recent, now)
	if len(c.recent) >= limit {
		c.until = now + g.bonus("CadenceDisabledMS")/1000
		c.locks++
	}
}

func (c *cadence) report(s map[string]float64, prefix string) {
	if len(c.recent) == 0 {
		return
	}
	s[prefix+"CadenceLocks"] = c.locks
	s[prefix+"CadencePeakPct"] = c.peak
}

func (f *fight) blockedBySupport(g *damageGroup) bool {
	s := &g.support.combat
	return f.now+timeEpsilon < s.until || !s.ready(f.now) || f.requiresCombo(g)
}

func (f *fight) requiresCombo(g *damageGroup) bool {
	return f.waitingForGift(g) || g.bonus("BifurcateCrit") > 0 && g.bonus("FinisherNeed") > f.availableCombo(g)
}

func (f *fight) setupCosts(g *damageGroup, r *calculation.Result) {
	if g.bonus("CadenceLimit")+g.bonus("SupportGlory")+g.bonus("SpeedPerRageStep")+g.bonus("BifurcateCrit") > 0 {
		f.independent = true
	}
	if g.bonus("BifurcateCrit") > 0 {
		assumption(r, "support.combo", "Для двойного броска нужны очки комбо. До их получения от других атак или из начальных условий группа не применяется.")
	}
	if g.damage.Stats["SupportShieldCost"] > r.Stats["EnergyShield"] {
		assumption(r, "support.shield", "Стоимость в энергетическом щите превышает его запас. Применение будет пропущено.")
	}
	if radius := g.bonus("ImpactRadius"); radius > 0 {
		area := g.damage.Mods.Resolve("SkillArea", nil).Apply(1, modifier.Exact)
		g.support.combat.impactRadius = radius * math.Sqrt(max(0, area)) / 10
		if f.gains.threshold <= 0 {
			missing(r, "enemyHeavyStunThreshold", "Для подсчёта вторичных волн укажите порог тяжёлого оглушения.")
		}
		assumption(r, "support.impact", "Волна поражает только других врагов. Указаны частота появления и радиус, без повторного урона оглушённой цели.")
	}
}

func (f *fight) shieldIssues(r *calculation.Result) {
	if f.chainState.short > 0 && f.rewards.wardSupport {
		diagnostic(r, "resource", "rotation.ward", "Применение пропущено из-за нехватки рунической защиты.")
	}
	if f.shieldMisses > 0 {
		r.Stats["DerangeShieldMisses"] = f.shieldMisses
		diagnostic(r, "resource", "rotation.derange", "Умение с Разладом требует дополнительной оплаты энергетическим щитом. При недостатке щита применение пропущено.")
	}
	if f.mystic.shortage > 0 {
		diagnostic(r, "resource", "rotation.mysticism", "Во время Мистицизма энергетического щита не хватило для оплаты чар.")
	}
}

func (f *fight) payExtraShield(g *damageGroup) {
	cost := g.damage.Stats["SupportShieldCost"]
	if cost <= 0 {
		return
	}
	pool := f.shieldPool()
	before := *pool
	*pool = max(0, before-cost)
	f.lostFullShield(before)
	g.support.combat.shieldSpent += cost
}
