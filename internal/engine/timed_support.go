package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Это время до выбранного удара, а не длительность всей ротации.
func timedBonuses(r *calculation.Result, m build.Model) {
	base := func(k string) float64 { return r.Modifiers.Resolve(k, nil).Base }
	if base("ChannelDamageCap") > 0 {
		seconds := math.Floor(max(0, configured(m, "supportChannelSeconds", 0)))
		amount := min(base("ChannelDamageCap"), seconds*base("ChannelDamageRate"))
		r.Modifiers.Add("Damage", modifier.More, amount, "support.channel")
		r.Stats["ChannelDamageMorePct"] = amount
	}
	if base("WaitingCritical") > 0 {
		seconds := math.Floor(max(0, configured(m, "critWaitSeconds", 0)))
		chance := min(base("WaitingCritCap"), seconds*base("WaitingCritRate"))
		penalty := max(base("WaitingBonusCap"), seconds*base("WaitingBonusRate"))
		r.Modifiers.Add("CritChance", modifier.Increase, chance, "support.waiting")
		r.Modifiers.Add("CritBonus", modifier.More, penalty, "support.waiting")
		r.Stats["WaitingCritChanceIncreasePct"] = chance
		r.Stats["WaitingCritBonusMorePct"] = penalty
	}
}

func elapsedInput(key, message string) supportOp {
	return func(a supportAction, _ float64) {
		if a.m.Config[key].Value == "" {
			missing(a.r, key, message)
		}
	}
}

var timedOps = map[string]supportOp{
	"support_chanelling_damage_+%_final_per_second_channelling":                   together(flat("ChannelDamageRate"), elapsedInput("supportChannelSeconds", "Укажите длительность поддержания до удара. Пока принято 0 секунд.")),
	"support_channelling_damage_cap":                                              flat("ChannelDamageCap"),
	"support_inevitable_criticals_critical_strike_chance_+%_cap":                  flat("WaitingCritCap"),
	"support_inevitable_criticals_critical_strike_chance_+%_per_second":           flat("WaitingCritRate"),
	"support_inevitable_criticals_critical_strike_multiplier_+%_final_cap":        flat("WaitingBonusCap"),
	"support_inevitable_criticals_critical_strike_multiplier_+%_final_per_second": flat("WaitingBonusRate"),
	"supported_by_inevitable_criticals":                                           together(fixed("WaitingCritical", 1), elapsedInput("critWaitSeconds", "Укажите время накопления критического удара. Пока принято 0 секунд.")),
}
