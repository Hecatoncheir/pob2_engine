package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

type sharedDefence struct {
	single, frozen bool
	recentUntil    float64

	series         defenceSeries
	stats          map[string]float64
	next, interval float64
	hits           int
}

func (f *fight) startDefence(m build.Model, r *calculation.Result) {
	s := r.Stats
	interval := enemyHitInterval(m, s)
	_, known := s["EstimatedHitTaken"]
	if !known || interval < .1 || interval > 120 || s["LifeUnreserved"] <= 0 || s["ReferencePhysicalHit"] > 0 {
		return
	}
	f.gems.shieldBlockable = m.Config["unblockable"].Value != "true"
	p := initialDefenceSeries(m, s)
	p.shared = true
	p.sorcery = configured(m, "baseWard", s["SorceryWardMaximum"])
	p.companion = configured(m, "companionLife", 0)
	f.defence = &sharedDefence{series: p, stats: s, interval: interval, next: interval}
	d := f.defence
	f.logShield = &d.series.shield
	f.mystic.shared = f.logShield
	d.single = m.Config["singleAttacker"].Value == "true"
	d.frozen = m.Config["enemyFrozen"].Value == "true"
	if m.Config["hitRecently"].Value == "true" {
		d.recentUntil = 4
	}
	if d.single {
		assumption(r, "defence.attacker", "Удары наносит выбранный противник. Пока он заморожен, его новые атаки пропускаются. Уже выпущенные снаряды не моделируются.")
	}
	s["SharedDefence"] = 1
	s["RotationSeconds"] = f.seconds
	assumption(r, "defence.series", "Прошедшие удары, затраты и восстановление используют общие запасы. Защита взята на начало боя. При гибели героя новые действия прекращаются. Для уже наложенных эффектов используется исходное окно расчёта.")
}

func (f *fight) defenceBoundary(at float64) float64 {
	d := f.defence
	if d == nil {
		return at
	}
	if len(d.series.phased) > 0 {
		at = min(at, d.series.phased[0].at)
	}
	return min(at, d.next)
}

// Запас ротации исключает последнюю единицу жизни, которую нельзя потратить на умение.
func (f *fight) receiveDefence() {
	d := f.defence
	if d == nil {
		return
	}
	p, s := &d.series, d.stats
	p.life, p.mana = f.life.current+1, f.mana.current
	s["HitRecentlyUptimePct"] += 100 * max(0, min(d.recentUntil, f.now)-p.at) / f.seconds
	p.recover(f.now, s)
	shield, hits := p.shield, d.hits
	if p.life > 0 && f.now+1e-9 >= d.next {
		life := p.life
		restore := f.armourForHit(d.stats)
		f.receiveAttack(d)
		restore()
		p.life = f.consumeSelfBlood(life, p.life)
	}
	f.lostFullShield(shield)
	f.air.crossing(f.mana.current, p.mana, f.now)
	s["IncomingManaLost"] += max(0, f.mana.current-p.mana)
	s["IncomingLifeLost"] += max(0, f.life.current+1-p.life)
	f.mana.current, f.life.current = p.mana, max(0, p.life-1)
	if p.life > 0 && d.hits > hits {
		f.returnThorns()
		f.resolveRetaliation(s["Armour"])
		f.fromIncoming(max(0, shield-p.shield))
	}
	if p.life <= 0 {
		f.dead = true
		s["DefenceDeathSeconds"] = f.now
		s["CharacterDeathPct"] = 100
	}
}

func (f *fight) finishDefence(s map[string]float64) {
	if f.defence == nil {
		return
	}
	p := f.defence.series
	if f.dead {
		s["RotationLifeRemaining"] = 0
	}
	s["DefenceLifeLeft"] = s["RotationLifeRemaining"]
	s["DefenceManaLeft"] = s["RotationManaRemaining"]
	s["DefenceShieldLeft"], s["RotationShieldRemaining"] = p.shield, p.shield
	if s["MaxRunicWard"] > 0 {
		s["DefenceWardLeft"], s["WardSpent"] = p.ward, p.wardSpent
	}
	if p.intercepted > 0 {
		s["ShadeIntercepted"] = p.intercepted
	}
}

func (f *fight) receiveAttack(d *sharedDefence) {
	d.next += d.interval
	f.rewards.reprieve.delay(d, f.now)
	if d.single && f.now < f.chainState.frozenUntil {
		d.stats["TimeStoppedHits"]++
		return
	}
	s := d.stats
	if d.single && (d.frozen || f.now+timeEpsilon < f.frost.until) {
		s["FrozenAttacksPrevented"]++
		return
	}
	if f.fortressBlock(d) || f.shieldBlock(d) || f.guardHit(d) || f.counterHit() {
		return
	}
	f.channelAttacked()
	d.hits++
	d.series.take(s)
	f.gems.timeMagic.wind = 0
	f.jadeDepleted()
	if f.gems.soak.end > f.now {
		f.gems.soak.amount += d.series.lastTaken
	}
	f.storeDamage(d)
	d.recentUntil = f.now + 4
	s["DefenceHits"] = float64(d.hits)
	s["IncomingHits"] = float64(d.hits)
	if s["RageWhenHit"] > 0 && d.series.life > 0 {
		before := f.rage.current
		f.rage.restore(s["RageWhenHit"])
		s["RageFromIncomingHits"] += f.rage.current - before
	}
}
