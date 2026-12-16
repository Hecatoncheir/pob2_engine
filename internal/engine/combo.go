package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// KeywordPopups, Combo, снимок 27398086. Скорость потери меняет
// длительность ожидания, после которого исчезает всё накопленное комбо.
const comboSeconds = 6

type comboMeter struct {
	combo, need, spent                         float64
	expiry, timeout, lost                      float64
	extra, remaining, window, deadline, reused float64
}

func comboSupport(r *calculation.Result, p clientmeta.Part, source string) bool {
	s := p.Stats
	switch p.ID {
	case "SupportFlowPlayer":
		speed := s["combo_falloff_speed_+%"]
		if speed == 0 || speed <= -100 {
			return false
		}
		r.Modifiers.Add("ComboFalloffSpeed", modifier.Increase, speed, source)
	case "SupportDelayedGratificationPlayer":
		count := s["conditional_skill_additional_usages_after_meeting_requirement"]
		ms := s["conditional_skill_additional_usages_duration_ms"]
		difficulty := s["difficulty_of_meeting_conditional_requirement_+%"]
		if count <= 0 || ms <= 0 || difficulty <= 0 {
			return false
		}
		r.Modifiers.Add("ExtraConditionalUses", modifier.Base, count, source)
		r.Modifiers.Add("ConditionalWindow", modifier.Base, ms/1000, source)
		r.Modifiers.Add("ConditionalDifficulty", modifier.Increase, difficulty, source)
	default:
		return false
	}
	return true
}

func newCombo(m build.Model, g *damageGroup, base float64) comboMeter {
	need := math.Ceil(g.damage.Mods.Resolve("ConditionalDifficulty", nil).Apply(base, modifier.Exact))
	speed := g.damage.Mods.Resolve("ComboFalloffSpeed", nil).Apply(1, modifier.Exact)
	timeout := comboSeconds / speed
	return comboMeter{
		combo: min(need, math.Floor(configured(m, "baseCombo", 0))), need: need,
		timeout: timeout, expiry: timeout, extra: g.bonus("ExtraConditionalUses"), window: g.bonus("ConditionalWindow"),
	}
}

func (c *comboMeter) expire(now float64) {
	if c.combo > 0 && now+timeEpsilon >= c.expiry {
		c.lost += c.combo
		c.combo = 0
	}
}

func (c *comboMeter) gain(now, amount float64) {
	c.expire(now)
	if amount > 0 {
		c.combo = min(c.need, c.combo+amount)
		c.expiry = now + c.timeout
	}
}

func (c *comboMeter) canRepeat(now float64) bool {
	return c.remaining > 0 && now+timeEpsilon < c.deadline
}

func (c *comboMeter) available(now float64) bool {
	c.expire(now)
	return c.canRepeat(now) || c.combo >= c.need
}

// Вызывается после оплаты. Повтор тратит обычные ресурсы умения,
// но не списывает комбо и не продлевает собственное окно.
func (c *comboMeter) spend(now float64) float64 {
	if c.canRepeat(now) {
		c.remaining--
		c.reused++
		return 0
	}
	c.spent += c.need
	c.combo = 0
	c.remaining = c.extra
	c.deadline = now + c.window
	return c.need
}
