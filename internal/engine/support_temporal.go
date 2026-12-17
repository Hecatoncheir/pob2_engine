package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Уровень прибавки огня берётся из таблицы поддерживаемой атаки.
// Внешний поджог сам по себе не даёт усиление.
func (a supportAction) temporary(g build.Gem) bool {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || chains[0].Unused || len(chains[0].Root.Parts) != 1 {
		return false
	}
	c := chains[0]
	p := c.Root.Parts[0]
	switch p.ID {
	case "SupportCombustionPlayer":
		level := a.valueLevel(p, g.Level)
		lo := p.Value(level, "support_fiery_demise_buff_grant_minimum_added_fire_damage")
		hi := p.Value(level, "support_fiery_demise_buff_grant_maximum_added_fire_damage")
		ms := p.Stats["support_fiery_demise_base_buff_duration"]
		if lo <= 0 || hi < lo || ms <= 0 {
			return false
		}
		flat("FieryDemiseMS")(a, ms)
		when("killsIgnitedBySkill", flat("FieryDemiseFire"))(a, (lo+hi)/2)
		assumption(a.r, "support.combustion", "Бонус огня действует после убийства врага, подожжённого этой атакой. Укажите это условие отдельно от внешнего поджога.")
		return true
	case "SupportReprievePlayer":
		return a.reprieve(c)
	}
	return false
}

func (a supportAction) reprieve(c clientmeta.Chain) bool {
	if len(c.Linked) != 1 || c.Linked[0].ID != "TriggeredReprievePlayer" || len(c.Linked[0].Parts) != 1 {
		return false
	}
	action := c.Linked[0]
	s := action.Parts[0].Stats
	ms := s["base_skill_effect_duration"]
	pct := -s["time_reprieve_debuff_action_speed_+%_final"]
	radius := s["active_skill_base_area_of_effect_radius"] / 10
	cd := float64(action.Cooldown[1][1])
	if ms <= 0 || pct <= 0 || pct >= 100 || radius <= 0 || cd <= 0 {
		return false
	}
	flat("ReprieveMS")(a, ms)
	flat("ReprieveSlow")(a, pct)
	flat("ReprieveRadius")(a, radius)
	flat("ReprieveCD")(a, cd/1000)
	assumption(a.r, "support.reprieve", "Замедление меняет интервал входящих атак, если их наносит один выбранный противник в радиусе эффекта.")
	return true
}

type reprieveWindow struct {
	slow           buffWindow
	distance, uses float64
}

func (f *fight) slowAttacker(g *damageGroup) {
	ms := g.bonus("ReprieveMS")
	u := &g.support.combat
	if ms <= 0 || f.now+timeEpsilon < u.reprieveReady {
		return
	}
	u.reprieveReady = f.now + g.bonus("ReprieveCD")
	v := &f.rewards.reprieve
	v.uses++
	area := g.damage.Mods.Resolve("SkillArea", nil).Apply(1, modifier.Exact)
	if v.distance > g.bonus("ReprieveRadius")*math.Sqrt(max(0, area)) {
		return
	}
	from := max(f.now, v.slow.end)
	v.slow.start(f.now, f.seconds, ms, g.bonus("ReprieveSlow")/100)
	v.delay(f.defence, from)
}

// Задерживается только незавершённая часть текущей атаки. Если атака
// закончилась внутри окна, остаток времени замедляет следующую.
func (v *reprieveWindow) delay(d *sharedDefence, from float64) {
	if d == nil || !d.single || d.next <= from || v.slow.end <= from {
		return
	}
	fraction := v.slow.value
	d.next += fraction * min(v.slow.end-from, (d.next-from)/(1-fraction))
}

type bloodDrops struct {
	generated, collected, delay, increase, duration float64
	skip                                            bool
	pending                                         []float64
	buff                                            buffWindow
	chance                                          remainder
}

func (b *bloodDrops) prepare(m build.Model, r *calculation.Result) {
	b.delay = configured(m, "pickupDelay", 0)
	b.skip = m.Config["skipRemnants"].Value == "true"
	b.increase = r.Modifiers.Resolve("LifeRegenRate", nil).Increased
}

func (b *bloodDrops) drop(now float64, g *damageGroup, n float64) {
	count := b.chance.take(n * g.bonus("BloodDropChance") / 100)
	if count <= 0 {
		return
	}
	b.generated += count
	if b.skip || b.delay*1000 >= g.bonus("DropDurationMS") {
		return
	}
	b.buff.value = g.bonus("BloodDropRegen")
	b.duration = g.bonus("BloodDropMS")
	for range int(count) {
		b.pending = append(b.pending, now+b.delay)
	}
}

func (b *bloodDrops) refill(f *fight, from, to float64) {
	for len(b.pending) > 0 && b.pending[0] <= to {
		at := b.pending[0]
		b.pending = b.pending[1:]
		b.recover(&f.life, from, at)
		b.collected++
		b.buff.start(at, f.seconds, b.duration, b.buff.value)
		from = at
	}
	b.recover(&f.life, from, to)
}

func (b *bloodDrops) recover(life *poolBudget, from, to float64) {
	if from < b.buff.end && life.regen > 0 && b.increase > -100 {
		stop := min(to, b.buff.end)
		base := life.regen
		life.regen += base * b.buff.value / (100 + b.increase)
		life.refill(from, stop)
		life.regen = base
		from = stop
	}
	life.refill(from, to)
}

func (b *combatRewards) fireAttack(g *damageGroup, now, factor float64) {
	value := b.fire.at(now)
	if value <= 0 || g.minion || g.damage.Stats["AttackDamagePct"] <= 0 {
		return
	}
	a := actionSeries{element: 2, flat: value, stacks: 1}
	a.addFlat(g, factor)
}
