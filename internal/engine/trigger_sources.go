package engine

import (
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Цена одной серии зависит от времени сотворения вложенных чар. Вместимость
// вызова ограничивает запас, но не увеличивает цену каждой серии.
func (b *triggerBank) invocation(m build.Model, g build.Gem, mods modifier.List, r *calculation.Result, source string) {
	t := b.profile
	b.cost = b.capacity
	b.capacity = mods.Resolve("EnergyCapacity", nil).Apply(t.Cap+t.Quality["capacity"]*float64(g.Quality)/1000, modifier.Exact)
	b.cooldown = clientmeta.Level(g.ID, g.Level).Cooldown
	if b.cost > b.capacity || b.cost <= 0 {
		warn(r, source, "Энергии вызова недостаточно даже для одной серии вложенных чар.")
		b.capacity = 0
		return
	}
	if b.nextInvocation == 0 {
		b.period = configured(m, "invocationInterval", 0)
		if b.period > 0 {
			b.period = max(b.period, b.cooldown)
			b.nextInvocation = b.period
		}
	} else {
		b.period = b.nextInvocation
	}
	assumption(r, source, "Вызов применяется с заданным интервалом или сразу при накоплении энергии. За одно применение расходуется доступный запас на полные серии.")
}

func (b *triggerBank) eventRate(m build.Model) float64 {
	t := b.profile
	amount := t.Stunned*configured(m, "playerStunsPerSecond", 0) + t.Metre*configured(m, "dodgeMetresPerSecond", 0) + t.Charm*configured(m, "charmChargesPerSecond", 0)
	if t.MinionCost > 0 {
		amount += configured(m, "minionDefenceLostPerSecond", 0) / t.MinionCost
	}
	return amount + b.power*(t.Kill*configured(m, "meleeKillsPerSecond", 0)+t.Stun*configured(m, "meleeStunsPerSecond", 0)+t.Heavy*configured(m, "meleeHeavyStunsPerSecond", 0))
}

func (b *triggerBank) checkEvents(m build.Model, r *calculation.Result, source string) {
	t := b.profile
	for _, e := range []struct {
		key     string
		value   float64
		message string
	}{
		{"playerStunsPerSecond", t.Stunned, "Укажите частоту оглушений героя."},
		{"dodgeMetresPerSecond", t.Metre, "Укажите расстояние кувырков в секунду."},
		{"charmChargesPerSecond", t.Charm, "Укажите расход зарядов оберегов в секунду."},
		{"minionDefenceLostPerSecond", t.MinionCost, "Укажите сумму относительной защиты погибших постоянных приспешников в секунду."},
		{"meleeKillsPerSecond", t.Kill, "Укажите число убийств в ближнем бою в секунду."},
	} {
		if e.value > 0 && m.Config[e.key].Value == "" {
			missing(r, source, e.message)
		}
	}
	if t.Heavy > 0 && m.Config["meleeStunsPerSecond"].Value == "" && m.Config["meleeHeavyStunsPerSecond"].Value == "" {
		missing(r, source, "Укажите частоту обычных или сильных оглушений в ближнем бою.")
	}
}

func (f *fight) checkIncomingEnergy(r *calculation.Result) {
	if f.defence != nil {
		return
	}
	for _, b := range f.banks {
		if !b.override && b.profile.Hit+b.profile.ShieldCost > 0 {
			missing(r, fmt.Sprintf("gem.%d.trigger", b.index), "Для энергии при попаданиях по герою задайте входящие удары или скорость накопления энергии.")
		}
	}
}

func (f *fight) fromCast(g *damageGroup) {
	f.ragingAreaCast(g)
	f.breakCry(g)
	f.creaturesOnUse(g)
	f.reactToUse(g)
	for _, b := range f.banks {
		t := b.profile
		if b.override {
			continue
		}
		if t.CastMS > 0 && clientmeta.HasTag(g.id, "Spell") {
			f.charge(b, t.CastMS*1000*clientmeta.CastSeconds(g.id))
		}
		if t.ManaCost > 0 && clientmeta.HasTag(g.id, "Attack") {
			f.charge(b, g.damage.Stats["ManaCost"]/t.ManaCost)
		}
	}
}

func (f *fight) fromIncoming(shield float64) {
	for _, b := range f.banks {
		if b.override {
			continue
		}
		amount := b.profile.Hit
		if cost := b.profile.ShieldCost; cost > 0 {
			amount += shield / cost
		}
		if amount > 0 {
			f.charge(b, amount)
		}
	}
}

func (b *triggerBank) boundary(now, dt float64) float64 {
	if b.blockInterval > 0 {
		return min(dt, max(0, b.nextBlock-now))
	}
	if b.nextInvocation > 0 {
		return min(dt, max(0, b.nextInvocation-now))
	}
	if b.ready > now+timeEpsilon {
		return min(dt, b.ready-now)
	}
	speed := b.external * b.gain
	if speed <= 0 {
		return dt
	}
	threshold := b.capacity
	if b.cost > 0 {
		threshold = b.cost
	}
	return min(dt, max(0, threshold-b.energy)/speed)
}

func (f *fight) invoke(b *triggerBank) {
	if b.nextInvocation > 0 {
		if f.now+timeEpsilon < b.nextInvocation {
			return
		}
		b.nextInvocation += b.period
	}
	if f.now+timeEpsilon < b.ready || b.energy+timeEpsilon < b.cost {
		return
	}
	b.ready = f.now + b.cooldown
	b.invocations++
	for b.energy+timeEpsilon >= b.cost && f.steps < eventLimit {
		b.energy = max(0, b.energy-b.cost*(1-b.refund))
		f.fireBank(b)
		f.steps++
	}
}
