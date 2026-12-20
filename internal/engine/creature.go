package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type creature struct {
	targets                                                              int
	ice                                                                  *iceArmour
	arrivals                                                             []ravenArrival
	joined                                                               float64
	leader                                                               *wolfLeader
	beetleLimit                                                          float64
	detonationLimit, searchRadius                                        float64
	explosionMiss                                                        bool
	profile                                                              clientmeta.Companion
	level                                                                int
	count, stop, life, more, increase, ready, overlap, flock, mana, last float64
	unique, burning                                                      bool
	basic, order                                                         *damageGroup
}

func hasSummon(g build.Gem) bool {
	if _, ok := clientmeta.Summon(g.ID); ok {
		return true
	}
	q, ok := sequenceOf(g)
	if !ok {
		return false
	}
	_, ok = clientmeta.Creature(q.Root.ID)
	return ok
}

func (q sequence) describeCreature(r *calculation.Result, source string) {
	if _, ok := clientmeta.Creature(q.Root.ID); !ok {
		warn(r, source, q.pending(r))
		return
	}
	t := q.Linked[0].Timing(q.level)
	r.Stats["MinionCommandManaCost"] = t.Cost["Mana"]
	r.Stats["MinionCommandSeconds"] = t.Cast
	if q.Root.ID == arsonistSummon {
		assumption(r, source+".targets", "Поджигатель выбирает по одному подходящему союзнику на команду. Здоровье и расстояние заданы для одинаковых целей.")
	}
	if q.Root.ID == "SummonSkeletalFrostMagesPlayer" {
		assumption(r, source+".ice", "Ледяная броня защищает союзников в области. Укажите силу и интервал ударов по приспешнику для расчёта ответного урона.")
	}
	assumption(r, source+".actors", "Одна цель в пределах досягаемости. Учитываются завершённые действия существ. Команда требует включения в условиях боя.")
}

func (a *actionSeries) newCreature(m build.Model, r *calculation.Result, stop float64) *creature {
	v, ok := clientmeta.Creature(a.Root.ID)
	if !ok {
		return nil
	}
	i := a.owner.index
	level := int(configured(m, "minionLevel", float64(clientmeta.Summons().Levels[a.level])))
	if m.Groups[i-1].MinionLevel > 0 {
		level = m.Groups[i-1].MinionLevel
	}
	if level < 1 || level > len(clientmeta.Summons().Damage) {
		warn(r, "minionLevel", "Нет базового урона для уровня существа.")
		return nil
	}
	c := &creature{profile: v, level: level, count: math.Floor(summonCount(m, i, a.owner.id)), stop: min(stop, max(0, configured(m, "minionLifetime", stop))),
		life: max(0, configured(m, "deadMinionLife", 0)), more: max(0, 1+a.root("active_skill_minion_damage_+%_final")/100),
		unique: m.Config["enemyUnique"].Value == "true", burning: m.Config["enemyBurning"].Value == "true",
		overlap: a.overlap, flock: max(0, math.Floor(configured(m, "flockRavens", 0))), mana: r.Stats["Mana"]}
	if !a.Root.Has("CreatesSkeletonMinion") {
		c.count = 1
	}
	if n := a.root("maximum_corpse_beetles_allowed"); n > 0 {
		c.count = min(n, max(0, math.Floor(configured(m, "corpseBeetles", 0))))
	}
	if n := a.root("minion_1%_damage_+%_per_X_player_strength"); n > 0 {
		c.increase = math.Floor(r.Stats["Str"] / n)
	}
	if v.Command.ID == detonateMinionAction {
		c.prepareArsonistExplosion(m, r, a)
		c.targets = int(configured(m, "alliedMinionsInRange", 1))
	}
	c.basic = a.creatureAction(m, c, v.Basic)
	c.order = a.creatureAction(m, c, c.profile.Command)
	a.prepareRavens(m, r, c, stop)
	if v.Command.ID == "IceArmourSkeletonMageMinion" {
		c.ice = newIceArmour(m, c, a.owner)
	}
	if a.Root.ID == azmeriWolf {
		a.prepareLeader(m, r, c)
	}
	return c
}

func (a *actionSeries) creatureAction(m build.Model, c *creature, skill clientmeta.CreatureSkill) *damageGroup {
	if skill.ID == "" {
		return nil
	}
	g := a.owner
	h := c.newHit(m, g, skill)
	d := native.SkillDamage{Target: g.damage.Target, Stats: map[string]float64{"MinionLevel": float64(c.level), "MinionCount": c.count, "SequencePart": 1}, Mods: g.damage.Mods}
	part := &damageGroup{id: skill.ID, index: g.index, actor: h, minion: true, automatic: true, damage: d}
	a.hits = append(a.hits, part)
	return part
}

func (p *rotationPlan) planGranted(m build.Model, r *calculation.Result, a *actionSeries) bool {
	if a.kind != "command" {
		return a.grantAllowed(m, r)
	}
	p.planCreature(m, r, a)
	return false
}

func (p *rotationPlan) planCreature(m build.Model, r *calculation.Result, a *actionSeries) {
	c := a.newCreature(m, r, p.fight.seconds)
	if c == nil || c.order == nil {
		return
	}
	a.creature = c
	a.passiveOnly = m.Config["minionSpecial"].Value != "true" || !c.available(m)
	if m.Config["minionSpecial"].Value == "true" && a.passiveOnly && c.profile.Command.ID != beetleOrder {
		warn(r, fmt.Sprintf("gem.%d.command", a.owner.index), "Нет подходящей цели или запаса существ для команды. Мана не списана.")
	}
	if a.interval > 0 {
		a.interval = max(a.interval, c.profile.Command.CooldownMS/1000)
	}
	c.last = max(0, configured(m, "minionTravelSeconds", 0))
	if a.Root.ID == "SummonInfernalHoundPlayer" {
		a.houndAura(m, r)
	}
	if c.profile.Command.ID == beetleOrder {
		a.prepareBeetles(p.fight, m, r)
	}
	a.startBasic()
	if a.owner.index == m.MainGroup {
		c.stats(r.Stats, "")
	}
	p.registerSequence(a.owner, a, r)
}

func (a *actionSeries) startBasic() {
	c := a.creature
	if c.basic == nil || !c.autonomous() {
		return
	}
	a.period = c.basic.actor.interval
	a.next = c.last + a.period
	if c.leader != nil {
		a.planWolfAction(c.last)
	}
}

func (c *creature) autonomous() bool {
	switch c.profile.Basic.ID {
	case "FlameSliceFireDjinn", "MistRavenDriveByAttack", "ApplyTangmazuSwarmAuraPlayer":
		return false
	}
	return true
}

func (c *creature) stats(s map[string]float64, key string) {
	s[key+"MinionCount"] = c.count
	s[key+"MinionLevel"] = float64(c.level)
	if c.basic == nil || !c.autonomous() {
		return
	}
	h := c.basic.actor
	s[key+"MinionAverageDamage"] = h.average
	if c.leader != nil {
		s[key+"MinionHitAfterDefence"] = h.parts.Total()
	}
	s[key+"MinionCritChance"], s[key+"MinionCritBonus"] = h.chance, h.bonus
	s[key+"MinionAttackRate"] = 1 / h.interval
	s[key+"MinionDPSBeforeDefence"] = h.average * c.count / h.interval
	s[key+"MinionUnitDPS"] = h.parts.Total() / h.interval
	s[key+"MinionDPS"] = h.parts.Total() * c.count / h.interval
}

func (a *actionSeries) basicAction(f *fight) {
	c := a.creature
	if f.now > c.stop+timeEpsilon {
		a.next = 0
		return
	}
	if c.profile.Command.ID == beetleOrder {
		a.hatch(f)
		return
	}
	if c.leader != nil {
		a.wolfAction(f)
		return
	}
	f.actorAttack(c.basic, f.now, c.count)
}

func (g *damageGroup) damagingUse() bool {
	if g.automatic || g.minion || g.damage.Stats["ChainGranted"] > 0 {
		return false
	}
	return clientmeta.HasTag(g.id, "Attack") || clientmeta.HasTag(g.id, "Spell")
}

func (f *fight) creaturesOnUse(g *damageGroup) {
	if !g.damagingUse() {
		return
	}
	for _, a := range f.chainState.active {
		c := a.creature
		if c == nil || c.profile.Basic.ID != "FlameSliceFireDjinn" || f.now < c.ready {
			continue
		}

		at := f.now + c.profile.Basic.CastMS/1000
		if at > c.stop {
			continue
		}
		c.ready = f.now + c.basic.actor.interval
		f.actorAttack(c.basic, at, c.count)
	}
}
