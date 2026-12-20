package engine

import (
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Порог срабатывания общий с поглощением состояний. Новая попытка
// обновления сама по себе не создаёт поджог.
type burnEffects struct {
	refresh, frozen, extra float64
	credit                 remainder
}

type activeBurn struct {
	owner                           *damageGroup
	raw, applied, duration, expires float64
	original, originalUntil         float64
}

type burnHistory struct {
	timed            bool
	exclusive        bool
	serial           int
	enabled, changed bool
	last             float64
	active           []activeBurn
}

func (f *fight) prepareBurn(m build.Model, r *calculation.Result, g *damageGroup) {
	if g.triggerSource != nil {
		return
	}
	b := &g.support.burn
	b.refresh = g.bonus("IgniteRefresh") / 100
	b.frozen = g.bonus("FrostfireBoost")
	b.extra = g.bonus("FrostfireExtra")
	if b.refresh+b.frozen <= 0 {
		return
	}
	if g.automatic || g.minion {
		warn(r, fmt.Sprintf("gem.%d.ignite", g.index), "Изменение поджога поддерживается для прямых попаданий самостоятельно применяемых умений.")
		return
	}
	t := &f.gems
	t.track = true
	t.burns.enabled = true
	if b.refresh > 0 && m.Config["enemyIgnited"].Value == "true" && t.igniteDPS > 0 {
		t.igniteDuration = configured(m, "initialIgniteDuration", t.igniteUntil)
	}
	assumption(r, "support.ignition", "Шансы на поджог и продление складываются до целого срабатывания. При обновлении или усилении учитывается время действия сильнейшего поджога от прямых попаданий. Для заморозки первый расход даёт базовое усиление, остальные — дополнительное.")
}

func (f *fight) beforeIgnition(g *damageGroup) {
	t, b := &f.gems, &g.triggerGroup().support.burn
	if !t.burns.enabled {
		return
	}
	t.burns.advance(f.now)
	if t.igniteUntil <= f.now && len(t.burns.active) > 0 {
		v := t.burns.active[t.burns.strongest()]
		t.igniteUntil, t.igniteDuration, t.igniteDPS = v.expires, v.duration, v.raw
	}
	if b.refresh <= 0 || t.igniteUntil <= f.now+timeEpsilon {
		return
	}
	crit := g.damage.ExpectedHits() * g.damage.Stats["CritChance"] / 100
	if b.credit.take(crit*b.refresh) < 1 {
		return
	}
	for i := range t.burns.active {
		hit := &t.burns.active[i]
		hit.expires = f.now + hit.duration
	}
	if t.igniteDuration > 0 {
		t.igniteUntil = max(t.igniteUntil, f.now+t.igniteDuration)
	}
	t.burns.changed = true
	t.add("IgniteRefreshes", 1)
}

func (t *gemTimeline) blocksIgnition(g *damageGroup, now float64) bool {
	if t.burns.timed {
		g.burnHistory = &t.burns
	}
	if !t.burns.exclusive {
		return false
	}
	g.burnHistory = &t.burns
	return t.igniteUntil > now+timeEpsilon
}

func (f *fight) igniteEvent(g *damageGroup, prior float64) {
	t := &f.gems
	f.beforeIgnition(g)
	if t.blocksIgnition(g, f.now) {
		return
	}
	chance, duration := g.damage.IgniteWindow(prior)
	credit := &t.ignites
	if g.companion != nil {
		credit = &g.companion.ignites
	}
	if duration <= 0 || credit.take(chance) < 1 {
		return
	}
	if g.companion == nil {
		f.actionGlory(g, "Ignite")
	}
	if x := &g.support.power; x.onIgnite > 0 && x.archon.take(x.onIgnite) > 0 {
		f.passive.gainArchon(f.now)
	}
	base := g.damage.IgnitePotency(prior)
	dps := base * f.frostfire(g)
	if g.companion == nil {
		f.breakByIgnite(g, dps, duration)
	}
	if t.igniteUntil <= f.now || t.igniteDPS <= dps {
		t.igniteDPS, t.igniteUntil, t.igniteDuration = dps, f.now+duration, duration
	}
	if !t.burns.enabled || dps <= 0 {
		return
	}
	f.recordIgnition(g, base, dps, duration)
}

func (f *fight) recordIgnition(g *damageGroup, base, dps, duration float64) {
	t := &f.gems
	// Первый удар пламени может тут же израсходовать новый поджог.
	// Сначала регистрируем его, чтобы вложенный разряд мог снять эффект.
	t.burns.record(activeBurn{owner: g, raw: dps, applied: g.damage.IgniteAfterDefence(dps), duration: duration, expires: f.now + duration, original: g.damage.IgniteAfterDefence(base), originalUntil: f.now + duration})
	if t.burns.exclusive {
		f.triggerBlueFlames(dps)
	}
}

func (f *fight) frostfire(g *damageGroup) float64 {
	b := g.triggerGroup().support.burn
	t := &f.gems
	if b.frozen <= 0 || f.frost.until <= f.now+timeEpsilon && (!t.initialFreeze || f.usedInitialFreeze) {
		return 1
	}
	extra := float64(f.hazards.freezeUses)
	f.hazards.freezeUses = 0
	f.hazards.frozen = false
	f.takeGemFreeze()
	f.usedInitialFreeze = true
	t.burns.changed = true
	t.add("FrostfireConsumed", 1+extra)
	return 1 + (b.frozen+extra*b.extra)/100
}

// Более слабый поджог может продолжиться после окончания сильного.
// Старый эффект удаляем только если новый перекрывает его и по времени.
func (b *burnHistory) record(v activeBurn) {
	keep := b.active[:0]
	for _, old := range b.active {
		if old.owner != v.owner || !v.covers(old) {
			keep = append(keep, old)
		}
	}
	b.active = append(keep, v)
	v.owner.burnHistory = b
}

func (v activeBurn) covers(old activeBurn) bool {
	return v.applied >= old.applied && v.expires >= old.expires && v.duration >= old.duration && v.original >= old.original && v.originalUntil >= old.originalUntil
}

// Сравниваем одни и те же успешные поджоги с продлением и без него.
// Прибавка к обычной оценке не включает время до первого попадания.
func (b *burnHistory) reference(to float64) (float64, float64) {
	var dps float64
	for _, v := range b.active {
		if v.originalUntil > b.last && v.original > dps {
			dps = v.original
			to = min(to, v.originalUntil)
		}
	}
	return dps, to
}

func (b *burnHistory) advance(to float64) {
	for b.last < to && len(b.active) > 0 {
		i := b.strongest()
		v := b.active[i]
		base, end := b.reference(min(to, v.expires))
		if b.exclusive || b.timed {
			base = 0
		}
		v.owner.burnDamage += max(0, v.applied-base) * (end - b.last)
		b.last = end
		b.expire()
	}
	b.last = to
}

func (b *burnHistory) strongest() int {
	best := 0
	for i := range b.active {
		if b.active[i].applied > b.active[best].applied {
			best = i
		}
	}
	return best
}

func (b *burnHistory) expire() {
	keep := b.active[:0]
	for _, v := range b.active {
		if v.expires > b.last+timeEpsilon {
			keep = append(keep, v)
		}
	}
	b.active = keep
}

func (t *gemTimeline) extinguish(now float64) {
	t.burns.advance(now)
	t.burns.active = nil
	t.igniteUntil, t.igniteDPS, t.igniteDuration = 0, 0, 0
}

func preventFreeze(a supportAction, _ float64) {
	metric("CannotFreeze")(a, 1)
	a.r.Modifiers.Add("CannotFreeze", modifier.Base, 1, a.source)
}
