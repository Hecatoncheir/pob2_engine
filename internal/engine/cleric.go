package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Один клерик в каждый момент занят только одним действием.
type cleric struct {
	prefix                                                    string
	stop, cast, cooldown, immunity, healCast, duration, regen float64
	at, ready                                                 float64
	raising                                                   bool
	target                                                    *clericWound
}

type clericClock struct {
	units  []cleric
	wounds []clericWound
	next   float64
}

func (v *reviveClock) prepareClerics(m build.Model, r *calculation.Result, groups []*damageGroup, seconds float64) {
	c := &v.clerics
	for _, g := range groups {
		if g.id != clientmeta.ClericGem || g.rate <= 0 {
			continue
		}
		healer := newCleric(g, seconds)
		for range int(g.damage.Stats["MinionCount"]) {
			c.units = append(c.units, healer)
		}
	}
	if len(c.units) == 0 {
		return
	}
	missing := max(0, configured(m, "alliedMinionMissingLife", 0))
	missing = min(missing, configured(m, "alliedMinionLife", missing))
	if missing > 0 {
		for range int(min(100, max(0, configured(m, "alliedMinionsInRange", 1)))) {
			c.wounds = append(c.wounds, clericWound{missing: missing})
		}
	}
	assumption(r, "gem.cleric", "Клерики сначала воскрешают доступных скелетов. Лечение действует на указанных раненых союзников в радиусе. Восстановление ограничено недостающим здоровьем.")
}

func newCleric(g *damageGroup, seconds float64) cleric {
	a := clientmeta.UndeadFor(g.id)
	speed := max(.01, g.damage.Mods.Resolve("MinionCastSpeed", nil).Apply(1, modifier.Exact))
	recovery := max(.01, g.damage.Mods.Resolve("MinionCooldown", nil).Apply(1, modifier.Exact))
	return cleric{
		prefix: fmt.Sprintf("Group%d", g.index), stop: g.aliveUntil(seconds),
		cast: a.Command.CastMS / 1000 / speed, cooldown: a.Command.CooldownMS / 1000 / recovery,
		immunity: g.damage.Stats["ClericImmunitySeconds"],
		healCast: a.Basic.CastMS / 1000 / speed, duration: a.Basic.Stats["base_skill_effect_duration"] / 1000,
		regen: g.damage.Stats["ClericLifePerSecond"],
	}
}

func (v *reviveClock) clericStep(now, seconds float64, s map[string]float64) {
	c := &v.clerics
	if len(c.units) == 0 {
		return
	}
	c.next = math.Inf(1)
	for i := range c.units {
		h := &c.units[i]
		if h.at > 0 && h.at <= now+timeEpsilon && h.at <= h.stop+timeEpsilon {
			v.finishCleric(h, now, seconds, s)
			h.at = 0
		}
	}
	c.assign(now, v.fallen, v.due)
}

type clericWound struct {
	missing, until float64
	busy           bool
}

func (c *clericClock) assign(now float64, fallen int, due float64) {
	for _, h := range c.units {
		if h.at > 0 && h.raising {
			fallen--
		}
	}
	for i := range c.units {
		h := &c.units[i]
		if h.at == 0 && now < h.stop {
			if fallen > 0 && h.canRaise(now, due) {
				h.raising = true
				h.at = now + h.cast
				fallen--
			} else {
				c.chooseWound(h, now)
			}
		}
		c.schedule(h, now, fallen > 0)
	}
}

func (h *cleric) canRaise(now, due float64) bool {
	return h.ready <= now+timeEpsilon && now+h.cast < due-timeEpsilon && now+h.cast <= h.stop+timeEpsilon
}

func (c *clericClock) chooseWound(h *cleric, now float64) {
	if now+h.healCast > h.stop {
		return
	}
	for i := range c.wounds {
		w := &c.wounds[i]
		if w.busy || w.missing <= 0 {
			continue
		}
		if w.until > now+timeEpsilon {
			c.next = min(c.next, w.until)
			continue
		}
		w.busy = true
		h.raising = false
		h.target = w
		h.at = now + h.healCast
		return
	}
}

func (c *clericClock) schedule(h *cleric, now float64, needsRevive bool) {
	if h.at > 0 && h.at <= h.stop+timeEpsilon {
		c.next = min(c.next, h.at)
	}
	if needsRevive && h.ready > now+timeEpsilon && h.ready < h.stop {
		c.next = min(c.next, h.ready)
	}
}

func (v *reviveClock) finishCleric(h *cleric, now, seconds float64, s map[string]float64) {
	if !h.raising {
		v.clerics.heal(h, now, seconds, s)
		return
	}
	for _, p := range v.packs {
		if p.dead == 0 {
			continue
		}
		p.change(now, -1)
		v.fallen--
		if v.fallen == 0 {
			v.due, v.retry = 0, 0
		}
		h.ready = now + h.cooldown
		s["ClericRevived"]++
		s[h.prefix+"ClericRevived"]++
		s["ClericProtectedSeconds"] += min(h.immunity, max(0, seconds-now))
		return
	}
}

func (c *clericClock) heal(h *cleric, now, seconds float64, s map[string]float64) {
	w := h.target
	w.busy = false
	w.until = min(now+h.duration, seconds)
	granted := min(w.missing, h.regen*max(0, w.until-now))
	w.missing -= granted
	s["ClericHealing"] += granted
	s[h.prefix+"ClericHealing"] += granted
	s["ClericHeals"]++
	h.target = nil
}
