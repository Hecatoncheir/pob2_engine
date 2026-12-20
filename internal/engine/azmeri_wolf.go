package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const azmeriWolf = "SummonAzmerianWolfPlayer"

type wolfLeader struct {
	dash, bite, selected                         *damageGroup
	howl                                         clientmeta.CreatureSkill
	howlSeconds, howlReady, dashReady, biteReady float64
	basicOnly                                    bool
}

func (a *actionSeries) prepareLeader(m build.Model, r *calculation.Result, c *creature) {
	c.leader = &wolfLeader{
		dash:        a.creatureAction(m, c, clientmeta.LeaderSkill("WolfPackleaderDashAttack")),
		bite:        a.creatureAction(m, c, clientmeta.LeaderSkill("WolfPackleaderLungeBite")),
		howl:        clientmeta.LeaderSkill("EGPackleaderPrimalInspiration"),
		howlSeconds: configured(m, "wolfHowlSeconds", 0), basicOnly: m.Config["wolfBasicOnly"].Value == "true"}
	for _, hit := range a.hits {
		hit.actor.wolf = true
	}
	c.leader.bite.actor.bleed = &native.BleedSeries{}
	key := fmt.Sprintf("Group%d", a.owner.index)
	life := configured(m, "baseCompanionLife", configured(m, "minionLifeBase", 0))
	life = a.owner.damage.Mods.Resolve("MinionLife", nil).Apply(life, modifier.Exact)
	life = a.owner.damage.Mods.Resolve("CompanionLife", nil).Apply(life, modifier.Exact)
	r.Stats[key+"CompanionMaximumLife"] = math.Floor(life * (1 + a.root(packLife)/100))
	assumption(r, key+".azmeri", "Волк выполняет одну команду за раз. Приоритет после приказа — вой, рывок, укус и обычная атака. Вой учитывается для героя рядом с волком при заданной длительности усиления.")
}

// Длительность самой атаки берётся из профиля волка. Перезарядка
// ограничивает повторный выбор и не мешает остальным действиям.
func (a *actionSeries) planWolfAction(start float64) {
	c := a.creature
	w := c.leader
	a.next = start + a.period
	w.selected = c.basic
	if w.basicOnly {
		return
	}
	switch {
	case w.howlSeconds > 0 && start+timeEpsilon >= w.howlReady:
		w.selected = nil
		a.next = start + w.howl.CastMS/1000
	case start+timeEpsilon >= w.dashReady:
		w.selected = w.dash
	case start+timeEpsilon >= w.biteReady:
		w.selected = w.bite
	}
}

func (a *actionSeries) wolfAction(f *fight) {
	w := a.creature.leader
	hit := w.selected
	switch hit {
	case nil:
		// BuffDefinitions 3096, primal_inspiration. Время усиления
		// не совпадает с временем произнесения или перезарядки воя.
		w.howlReady = f.now + (w.howl.CooldownMS-w.howl.CastMS)/1000
		f.gems.inspiration.start(f.now, f.seconds, w.howlSeconds*1000, 20)
		f.gems.add("AzmeriHowls", 1)
		f.gems.stats["PrimalInspirationSeconds"] = f.gems.inspiration.uptime
	case w.dash:
		w.dashReady = f.now - a.period + hit.actor.skill.CooldownMS/1000
	case w.bite:
		w.biteReady = f.now - a.period + hit.actor.skill.CooldownMS/1000
	}
	if hit != nil {
		f.actorAttack(hit, f.now, 1)
	}
	a.planWolfAction(f.now)
}

func (f *fight) wolfStrike(g *damageGroup, n float64) {
	h := g.actor
	cold := h.average * n * f.gems.predator.factor(f.now) * f.gems.moon.at(f.now) / 100 * max(0, 1-g.damage.Target.Resist["Cold"]/100)
	h.coldTotal += cold
	f.gems.add("AzmeriLunarCold", cold)
	if h.skill.Stats["maim_on_hit_%"] >= 100 {
		v := clientmeta.Hazards().Maim
		f.gems.wolfMaim.start(f.now, f.seconds, v[2]*1000, v[1])
		f.gems.stats["AzmeriMaimSeconds"] = f.gems.wolfMaim.uptime
	}
	if h.bleed != nil {
		d := native.SkillDamage{Target: g.damage.Target, Stats: map[string]float64{
			"PhysicalAverage": h.bleedBase, "HitChance": 100, "CritChance": h.chance, "CritBonus": h.bonus}}
		h.bleed.Add(d, f.now, h.skill.Stats["bleed_on_hit_with_attacks_%"], 0)
	}
}
