package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Запас общий с «Извлечением души». Ни время поддержания, ни количество
// потраченного Разложения не должны вычисляться второй раз после боя.
func (f *fight) decayAttack(g *damageGroup) {
	t := &f.gems
	s := t.stats
	if s["ChayulaDecayPerHit"] <= 0 || !heroDecayAttack(g) {
		return
	}
	hits := g.damage.ExpectedHits()
	if hits <= 0 {
		return
	}
	prior := s["ChayulaAttackHits"]
	gain := hits * s["ChayulaDecayPerHit"]
	t.decay.amount += gain
	s["ChayulaAttackHits"] += hits
	s["ChayulaDecayApplied"] += gain
	s["DecayApplied"] += gain
	if t.decay.killingHit > 0 && s["ChayulaAttackHits"]+timeEpsilon >= t.decay.killingHit {
		// Остаток серии относится к следующей цели.
		rest := max(0, prior+hits-t.decay.killingHit) * s["ChayulaDecayPerHit"]
		t.decay.amount -= rest
		t.decay.killingHit = 0
		t.explodeDecay("ChayulaKillingBlows")
		t.decay.amount = rest
	}
}

func heroDecayAttack(g *damageGroup) bool {
	return heroHitSource(g) && (clientmeta.HasTag(g.id, "Attack") || g.damage.Stats["AttackDamagePct"] > 0)
}

func heroHitSource(g *damageGroup) bool {
	if g.minion || g.actor != nil || g.casterSlot > 0 || g.companion != nil || clientmeta.HasTag(g.id, "Herald") {
		return false
	}
	if clientmeta.HasTag(g.id, "ThrowsTrap") || clientmeta.HasTag(g.id, "Totem") || clientmeta.HasTag(g.id, "SummonsTotem") {
		return false
	}
	return true
}

func (t *gemTimeline) explodeDecay(event string) {
	if t.decay.amount <= 0 {
		return
	}
	spent := t.decay.amount
	t.decay.amount = 0
	t.add(event, 1)
	t.add("DecayConsumed", spent)
	t.add("ChayulaDecayConsumed", spent)
	t.add("ChayulaExplosions", 1)
	t.add("ChayulaExplosionDamage", spent*t.stats["ChayulaDamagePerDecay"])
}

// Игрок может потратить запас между действиями. Незавершённое применение
// занимает остаток времени, но не успевает поглотить Разложение.
func (f *fight) dreamersWrath() {
	t := &f.gems
	if t.decay.threshold <= 0 || t.decay.amount < t.decay.threshold || f.dead {
		return
	}
	duration := t.stats["DreamersWrathSeconds"]
	if duration <= 0 || f.now >= f.seconds {
		return
	}
	end := f.now + duration
	f.until(min(end, f.seconds))
	if !f.dead && end <= f.seconds+timeEpsilon {
		t.explodeDecay("DreamersWrathUses")
	}
}

func (f *fight) reportHerald(s map[string]float64) {
	if s["ChayulaDecayPerHit"] <= 0 {
		return
	}
	s["ChayulaDecayRemaining"] = f.gems.decay.amount
}
