package engine

import (
	"math"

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
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	r.Stats["CryPowerStep"] = p.Stats["warcry_empowers_per_X_monster_power"]
	r.Stats["CryPowerLimit"] = p.Stats["warcry_empowers_per_X_monster_power_mp_cap"]
	r.Stats["CryAftershocks"] = p.Stats["seismic_cry_slam_skill_additional_aftershocks"]
	r.Stats["CryAftershockMorePct"] = a.QualityBonus(g.Quality, "seismic_cry_slam_skill_aftershock_damage_+%_final")
	assumption(r, source, "Клич усиливает следующие мощные удары при попадании по оглушённой или подготовленной к оглушению цели. Мощь берётся из условий боя.")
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
	if cost := g.bonus("CryRageCost"); cost > 0 {
		if f.rage.current < cost+f.rageCost || !f.pay(g) {
			return false
		}
		f.rage.spend(cost)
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

type seismicCry struct {
	eligible                                                   bool
	power, remaining, waves, bonus, savedChance, created, used float64
	spared                                                     remainder
}

func (f *fight) seismicWaves(g *damageGroup, factor float64) {
	c, s := &f.cry, g.damage.Stats
	if step := s["CryPowerStep"]; step > 0 {
		extra := f.breakCryIce(g)
		power := g.cryPower(c.power)
		if c.eligible && power > 0 && g.damage.ExpectedHits() > 0 {
			c.remaining = max(1, math.Floor(min(power, s["CryPowerLimit"])/step)) + extra
			c.waves = s["CryAftershocks"]
			c.bonus = s["CryAftershockMorePct"]
			c.savedChance = g.bonus("SaveExertion")
		}
		return
	}
	if c.remaining <= 0 || g.automatic || !clientmeta.HasTag(g.id, "Slam") {
		return
	}
	c.used++
	if c.spared.take(c.savedChance/100) == 0 {
		c.remaining--
	}
	for range int(c.waves) {
		f.strikeOnce(g, factor*(1+c.bonus/100))
		f.placeAftershockGround(g)
		g.aftershocks++
		c.created++
	}
}

func (c seismicCry) report(s map[string]float64) {
	if c.used+c.remaining > 0 {
		s["SeismicEmpoweredSlams"] = c.used
		s["SeismicAftershocks"] = c.created
		s["SeismicExertionsRemaining"] = c.remaining
	}
}
