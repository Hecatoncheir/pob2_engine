package engine

import (
	"maps"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func (f *fight) consumeDaze() {
	c := &f.control
	c.dazeTime -= max(0, c.dazedUntil-f.now)
	c.dazedUntil = f.now
}

func (u *useEffects) guarantee(d native.SkillDamage) {
	u.dazesConsumed++
	u.extraHits += 1 - d.Stats["HitChance"]/100
}

// Оцепенение расходуется первым попаданием. Если один шаг объединяет
// несколько ударов, для остальных сохраняется обычная проверка меткости.
func guaranteedHit(d native.SkillDamage) native.SkillDamage {
	if d.Stats == nil || d.Stats["HitChance"] >= 100 {
		return d
	}
	chance := d.Stats["HitChance"] / 100
	hits := max(1, d.Target.HitsPerUse)
	landed := 1 + (hits-1)*chance
	d.Stats = maps.Clone(d.Stats)
	d.Stats["HitChance"] = 100 * landed / hits
	before := d.Stats["CritChance"]
	base, known := d.Stats["BaseAttackCritChance"]
	if !known || d.Mods.Resolve("CritChanceFinal", nil).Known {
		return d
	}
	after := before + (base-before)/landed
	bonus := d.Stats["CritBonus"] / 100
	d.Stats["CritChance"] = after
	return d.Scaled((100 + after*bonus) / (100 + before*bonus))
}

func (f *fight) dazzlingStrike(g *damageGroup, factor, bleedChance, bleedMore float64) {
	f.consumeDaze()
	g.support.guarantee(g.damage)
	original, alternate := g.damage, g.armour.alternate
	g.damage = guaranteedHit(original)
	g.armour.alternate = guaranteedHit(alternate)
	f.applyStrike(g, factor, bleedChance, bleedMore)
	g.damage, g.armour.alternate = original, alternate
}

func (f *fight) recordPhysicalHit(g *damageGroup) {
	switch {
	case f.armour != nil:
		f.hitArmour(g, g.damage, 1)
	case g.support.dazzle || g.basic != nil || g.shattering != nil:
		// Урон гарантированного удара может отличаться от остальных в серии.
		g.armour.record(g.damage, f.seconds)
	default:
		g.armourLoss += g.damage.PhysicalLoss(1)
	}
}
