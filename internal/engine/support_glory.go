package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// KeywordPopups, Glory, клиент 27398086. Слава расходуется отдельно
// для каждого умения. Интервал в полсекунды относится к одной цели.
type gloryMeter struct {
	keepChance, kept                             float64
	keepRoll                                     remainder
	need, current, earned, spent, lost           float64
	fromAttack, fromLife, attackReady, decayFrom float64
}

func newGloryMeter(m build.Model, g *damageGroup) gloryMeter {
	need := math.Ceil(g.damage.Mods.Resolve("ConditionalDifficulty", nil).Apply(g.bonus("SupportGlory"), modifier.Exact))
	gain := g.damage.Mods.Resolve("GloryGeneration", nil).Apply(1, modifier.Exact) / 100
	return gloryMeter{need: need, keepChance: g.damage.Stats["SolarisGloryKeepChance"], current: min(need, configured(m, "initialGlory", 0)), decayFrom: 15,
		fromLife: g.bonus("GloryPerLife") * gain, fromAttack: g.bonus("GloryPerAttack") * gain}
}

func (v *gloryMeter) decay(now float64) {
	if now <= v.decayFrom || v.need == 0 {
		return
	}
	loss := min(v.current, (now-v.decayFrom)*2)
	v.current -= loss
	v.lost += loss
	v.decayFrom = now
}

func (v *gloryMeter) ready(now float64) bool {
	v.decay(now)
	return v.current+timeEpsilon >= v.need
}

func (v *gloryMeter) spend() {
	v.current = v.keepRoll.take(min(100, v.keepChance)/100) * v.need * 0.4
	v.spent += v.need - v.current
	v.kept += v.current
}

func (v *gloryMeter) earn(now, amount float64) {
	if amount <= 0 {
		return
	}
	v.decay(now)
	n := min(v.need-v.current, amount)
	v.current += n
	v.earned += n
	v.decayFrom = now + 15
}

func (v *gloryMeter) attack(now, hits, power float64) {
	if now+timeEpsilon < v.attackReady || v.fromAttack == 0 {
		return
	}
	v.earn(now, v.fromAttack*power*min(1, hits))
	v.attackReady = now + .5
}

func (f *fight) fromLifeCost(g *damageGroup, life float64) {
	if life <= 0 {
		return
	}
	for _, other := range f.conditional {
		if other != g {
			v := &other.support.combat
			v.earn(f.now, v.fromLife*life)
		}
	}
}
