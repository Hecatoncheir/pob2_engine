package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

func mysticSupport(p clientmeta.Part) bool {
	if len(p.Flags) != 1 || !p.Has("you_have_mysticism_while_on_full_energy_shield") {
		return false
	}
	for k := range p.Stats {
		if k != "skill_mysticism_lingers_x_ms" && k != "skill_mysticism_effect_+%" {
			return false
		}
	}
	return len(p.Values) == 0 && p.Stats["skill_mysticism_lingers_x_ms"] > 0
}

// KeywordPopups и GameConstants, клиент 27398086. Два источника одного
// эффекта не перемножаются. Второй ранг усиливает базовые 15%.
func mysticismBonus(r *calculation.Result, p clientmeta.Part) {
	s := r.Stats
	more := math.Floor(15 * (1 + p.Stats["skill_mysticism_effect_+%"]/100))
	s["MysticismMorePct"] = max(s["MysticismMorePct"], more)
	s["MysticismLingerSeconds"] = p.Stats["skill_mysticism_lingers_x_ms"] / 1000
}

type mysticism struct {
	shared                                      *float64
	more, linger, until, spent, casts, shortage float64
}

func (f *fight) prepareMysticism(m build.Model, s map[string]float64) {
	if s["MysticismMorePct"] == 0 || s["EnergyShield"] <= 0 {
		return
	}
	if combatMode(m) == "manual" && (m.Config["fullEnergyShield"].Value == "false" || m.Config["hasEnergyShield"].Value == "false") {
		return
	}
	f.mystic = mysticism{more: s["MysticismMorePct"], linger: s["MysticismLingerSeconds"]}
}

func (f *fight) shieldPool() *float64 {
	if f.mystic.shared != nil {
		return f.mystic.shared
	}
	return &f.sacrifice.current
}

func (f *fight) fullShield() bool {
	return f.sacrifice.max > 0 && *f.shieldPool()+timeEpsilon >= f.sacrifice.max
}

func (f *fight) lostFullShield(before float64) {
	if f.mystic.more > 0 && before >= f.sacrifice.max && !f.fullShield() {
		f.mystic.until = f.now + f.mystic.linger
	}
}

func (f *fight) mysticSpell(g *damageGroup) bool {
	if f.mystic.more == 0 || g.minion || !clientmeta.IsSpell(g.id) {
		return false
	}
	return f.fullShield() || f.now+timeEpsilon < f.mystic.until
}

func (f *fight) canSpendShield(g *damageGroup) bool {
	cost := g.damage.Stats["SupportShieldCost"]
	if f.mysticSpell(g) {
		cost += g.damage.Stats["ManaCost"]
	}
	if cost <= *f.shieldPool()+timeEpsilon {
		return true
	}
	if g.damage.Stats["SupportShieldCost"] > 0 {
		f.shieldMisses++
	} else {
		f.mystic.shortage++
	}
	return false
}

func (f *fight) payShield(g *damageGroup) {
	pool := f.shieldPool()
	before := *pool
	amount := g.damage.Stats["ManaCost"]
	*pool = max(0, before-amount)
	f.lostFullShield(before)
	f.mystic.spent += amount
	f.mystic.casts++
	g.mysticMore = f.mystic.more
}

func (f *fight) reportMysticism(s map[string]float64) {
	if f.mystic.more == 0 {
		return
	}
	s["MysticismCasts"] = f.mystic.casts
	s["MysticismShieldSpent"] = f.mystic.spent
	s["MysticismShieldMisses"] = f.mystic.shortage
	s["RotationShieldRemaining"] = *f.shieldPool()
}

func (f *fight) sacrificeForSpell(g *damageGroup) float64 {
	v := &f.sacrifice
	if f.mystic.more == 0 || v.cost == 0 {
		return v.cast(g, f.now)
	}
	pool := f.shieldPool()
	before := *pool
	v.current = before
	factor := v.cast(g, f.now)
	*pool = v.current
	f.lostFullShield(before)
	if f.defence != nil && before > v.current && g.bonus("SacrificeKeepsRecharge") == 0 {
		f.defence.series.shieldStart = v.start
	}
	return factor
}
