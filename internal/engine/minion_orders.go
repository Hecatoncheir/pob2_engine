package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Игрок оплачивает приказ один раз. После этого время занимает существо.
// Два разных приказа одному существу не исполняются одновременно.
type minionOrder struct {
	bubbleMana                                    float64
	owner, hit                                    *damageGroup
	skill                                         clientmeta.CreatureSkill
	key, name                                     string
	delay, cooldown, stop, hits, stages, interval float64
	ground, dual, slam                            bool
}

type orderState struct {
	fireUntil            float64
	leaveCorpses         bool
	list                 []*minionOrder
	insideBubble         bool
	weakness, weakUntil  float64
	flask                remainder
	exertions, extraFire float64
}

func (p *rotationPlan) prepareOrders(m build.Model, r *calculation.Result) {
	state := &p.fight.gems.orders
	state.insideBubble = m.Config["djinnTargetInsideBubble"].Value == "true"
	for _, g := range p.manual {
		if g.rite == nil {
			continue
		}
		profile, ok := clientmeta.Order(g.rite.id)
		if !ok {
			continue
		}
		p.fight.independent = true
		order := p.newOrder(m, r, g, profile)
		if order == nil {
			g.ready = p.fight.seconds
			continue
		}
		g.commandOrder = order
		state.list = append(state.list, order)
		if order.hit != nil {
			p.groups = append(p.groups, order.hit)
		}
	}
}

func (p *rotationPlan) newOrder(m build.Model, r *calculation.Result, g *damageGroup, profile clientmeta.Companion) *minionOrder {
	level := int(configured(m, "minionLevel", float64(clientmeta.Summons().Levels[g.rite.level])))
	if n := m.Groups[g.index-1].MinionLevel; n > 0 {
		level = n
	}
	key := fmt.Sprintf("Group%dOrder", g.index)
	r.Stats[key+"Completed"] = 0
	if level <= 0 || level > len(clientmeta.Summons().Damage) {
		missing(r, key, "Задайте уровень призванного существа для этой команды.")
		return nil
	}
	if m.Config["commandMinionAbsent"].Value == "true" {
		diagnostic(r, "info", key, "Приспешник недоступен. Команда не расходует ману.")
		return nil
	}
	c := &creature{profile: profile, level: level, count: 1, more: 1, unique: m.Config["enemyUnique"].Value == "true", burning: m.Config["enemyBurning"].Value == "true"}
	skill := profile.Command
	v := &minionOrder{owner: g, skill: skill, key: key, name: profile.Variety, hits: 1}
	v.stop = min(p.fight.seconds, configured(m, "minionLifetime", p.fight.seconds))
	v.cooldown = skill.CooldownMS / 1000
	v.delay = skill.CastMS / 1000 / max(.01, g.damage.Mods.Resolve("MinionCastSpeed", nil).Apply(1, modifier.Exact))
	g.ready = max(g.ready, configured(m, "minionTravelSeconds", 0))
	v.configure(m, r, c)
	r.Stats[key+"ActorSeconds"] = v.delay
	r.Stats[key+"Cooldown"] = v.cooldown
	r.Stats[key+"MinionLevel"] = float64(level)
	assumption(r, key, "Отдельный приказ предполагает уже призванное существо. Заданы время до прибытия и срок жизни. Приспешник может выполнять только одну команду одновременно.")
	return v
}

func (v *minionOrder) configure(m build.Model, r *calculation.Result, c *creature) {
	s := v.skill.Stats
	v.ground = m.Config["enemyOnChilledGround"].Value == "true"
	switch v.skill.ID {
	case "ESRechargeForceRestartWaterDjinn", "ChilledGroundOasisConvertWaterDjinn":
		return
	case "WarcrySquire", "ShieldWallSquire", "LeapSlamSquire":
		v.setupSquire(m, r)
		if v.skill.ID == "WarcrySquire" {
			return
		}
	case "FireRuneFireDjinn":
		v.hits = min(s["fire_djinn_number_of_flame_runes_placed"], configured(m, "djinnProjectileHits", 1))
	case "MassFusilladeFireDjinn":
		v.hits = min(s["base_number_of_projectiles"], configured(m, "djinnProjectileHits", 1))
	case "ExplosiveTeleportSandDjinn":
		v.hits = configured(m, "djinnTeleports", 1)
		v.interval = v.delay
	case "HandSlamSandDjinn":
		v.sandStages(m, r)
	}
	actor := actionSeries{owner: v.owner}
	v.hit = actor.creatureAction(m, c, v.skill)
	r.Stats[v.key+"Average"] = v.hit.actor.average
}

func (v *minionOrder) sandStages(m build.Model, r *calculation.Result) {
	v.stages = min(configured(m, "djinnSlamStages", 1), v.skill.Stats["sand_djinn_hand_slam_maximum_number_of_stages"])
	v.delay *= v.stages
	g := v.owner
	a := clientmeta.Actions(g.id)[0].Root
	s := g.damage.Stats
	s["BaseManaCost"] = math.Floor(a.Timing(g.rite.level).Cost["ManaPerMinute"] * v.delay / 60)
	s["ManaCost"] = s["BaseManaCost"]
	skill := calculation.Result{Stats: s, Modifiers: g.damage.Mods}
	finalSkillCosts(&skill)
	r.Stats[v.key+"Stages"] = v.stages
	r.Stats[v.key+"ManaCost"] = s["ManaCost"]
}

func (f *fight) issueOrder(g *damageGroup) bool {
	v := g.commandOrder
	if v == nil {
		return false
	}
	at := f.now + v.delay
	until := at
	if v.skill.ID == "ExplosiveTeleportSandDjinn" {
		until += min(v.skill.Stats["base_skill_effect_duration"]/1000, v.interval*max(0, v.hits-1))
	}
	for _, other := range f.gems.orders.list {
		if other.name == v.name {
			other.owner.ready = max(other.owner.ready, until)
		}
	}
	g.ready = max(g.ready, f.now+v.cooldown)
	if at <= v.stop+timeEpsilon {
		if at <= f.now+timeEpsilon {
			f.resolveOrder(v)
		} else {
			f.queueAttack(scheduledAttack{at: at, order: v})
		}
	} else {
		f.gems.add(v.key+"Interrupted", 1)
	}
	return true
}

func (f *fight) orderImpact(v *minionOrder, at, hits, multiplier float64) {
	if at > v.stop+timeEpsilon {
		return
	}
	e := scheduledAttack{at: at, hit: v.hit, factor: hits, orderMultiplier: multiplier}
	if at <= f.now+timeEpsilon {
		f.resolveOrdinaryAttack(e)
		return
	}
	f.queueAttack(e)
}

func (f *fight) resolveOrder(v *minionOrder) {
	if v.key != "" {
		f.gems.add(v.key+"Completed", 1)
	}
	switch v.skill.ID {
	case "WaterBubbleWaterDjinn", "ESRechargeForceRestartWaterDjinn", "ChilledGroundOasisConvertWaterDjinn", "ChilledGroundBurstWaterDjinn":
		f.waterOrder(v)
	case "LeapSlamSquire", "WarcrySquire", "ShieldWallSquire":
		f.squireOrder(v)
	case "HandSlamSandDjinn":
		f.sandSlam(v)
	case "ExplosiveTeleportSandDjinn":
		f.teleports(v)
	default:
		f.fireOrder(v)
	}
}
