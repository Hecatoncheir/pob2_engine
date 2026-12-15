package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func addWarcry(r *calculation.Result, g build.Gem, rule clientmeta.ChargeSkill, source string) string {
	hit, ok := rule.Damage[g.Level]
	if !ok || rule.CastMS <= 0 {
		warn(r, source, "Для этого уровня клича нет шкалы урона.")
		return ""
	}
	r.Modifiers.Add("Seconds", modifier.Base, rule.CastMS/1000, source)
	r.Modifiers.Add("CannotCrit", modifier.Base, 1, source)
	warn(r, source, "Учтён урон самого клича и обход перезарядки за заряд выносливости. Дополнительные волны последующих мощных ударов не учтены.")
	return addGemDamage(r, []any{"physical", hit[0], hit[1]}, source)
}

// Обычное применение запускает таймер. Во время перезарядки клич
// можно оплатить зарядом. При нехватке маны этот заряд сохраняется.
func (f *fight) startAction(g *damageGroup) bool {
	if g.charge.Kind != "warcry" || g.bonus("FreeWarcryCooldown") > 0 {
		return f.pay(g)
	}
	if f.now+1e-9 >= g.ready {
		if !f.pay(g) {
			return false
		}
		g.ready = f.now + g.damage.Stats["Cooldown"]
		return true
	}
	pool := &f.charges.pools[endurance]
	if pool.current < 1 || g.bonus("NoChargeSpend") > 0 {
		pool.missed++
		return false
	}
	if !f.pay(g) {
		return false
	}
	spent := f.charges.consume(g, endurance, 1)
	if amount := spent * g.damage.Stats["LifePerEndurance"]; amount > 0 {
		gain := min(amount, max(0, f.life.cap-f.life.current))
		f.life.current += gain
		f.life.recovered += gain
	}
	return true
}
