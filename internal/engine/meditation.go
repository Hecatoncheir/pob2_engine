package engine

import "math"

const meditateAction = "MeditatePlayer"
const meditationSpeed = "meditate_energy_shield_recharge_rate_+%_final"

// KeywordPopups.Overflow, клиент 27491293. Обычная перезарядка не
// увеличивает избыток, но и не уничтожает уже накопленный щит.
func rechargeShield(current, limit, amount float64) float64 {
	return current + min(max(0, limit-current), amount)
}

func (f *fight) meditate(g *damageGroup) {
	s := f.gems.stats
	limit := math.Floor(s["EnergyShield"] * 1.5)
	rate := s["EnergyShieldRechargePerSecond"] * (1 + g.damage.Stats["MeditationMorePct"]/100)
	s["MeditationShieldLimit"], s["MeditationRechargePerSecond"] = limit, rate
	if rate <= 0 {
		g.ready = f.seconds
		return
	}
	duration := min(f.seconds-f.now, (limit-*f.shieldPool())/rate)
	if duration <= timeEpsilon {
		g.ready = f.seconds
		return
	}
	if !f.beginStrike(g, duration) {
		return
	}
	g.uses++
	start := f.now
	f.meditation = rate
	if d := f.defence; d != nil {
		d.series.meditating = true
		d.series.shieldStart = start
	}
	f.until(start + duration)
	if d := f.defence; d != nil {
		d.series.meditating = false
	}
	f.meditation = 0
	s["MeditationSeconds"] += f.now - start
	s["MeditationShieldAtEnd"] = *f.shieldPool()
}

func (f *fight) rechargeDuringAction(to float64) {
	if f.meditation == 0 {
		f.sacrifice.advance(f.now, to)
		return
	}
	pool := f.shieldPool()
	s := f.gems.stats
	next := rechargeShield(*pool, s["MeditationShieldLimit"], (to-f.now)*f.meditation)
	s["MeditationShieldRecovered"] += next - *pool
	*pool = next
}

func (f *fight) meditationInterrupted() bool {
	if f.meditation == 0 || f.defence == nil || f.defence.series.meditating {
		return false
	}
	f.gems.add("MeditationInterrupted", 1)
	return true
}
