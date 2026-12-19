package engine

import (
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Убийство одного врага не должно одновременно засчитываться каждой группе.
// Число событий задаётся для основной группы. За каждый шаг берём только
// события, до которых дошла ротация и для которых было попадание.
type combatRewards struct {
	wardSupport                   bool
	fire                          buffWindow
	bloodDrops                    bloodDrops
	reprieve                      reprieveWindow
	shield                        float64
	main                          int
	kills, slices                 eventBudget
	landed, verisium              remainder
	blood, sand                   bool
	bloodUsed, sandUsed, frenzies float64
	edge                          buffWindow
	edgePeak, stacks              float64
	infusions                     fireSupply
	wind                          windStacks
}

type eventBudget struct{ limit, done float64 }

func (b *eventBudget) due(f *fight) float64 {
	if b.done >= b.limit || f.seconds <= 0 {
		return 0
	}
	n := min(b.limit, math.Ceil(f.now*b.limit/f.seconds-timeEpsilon))
	count := max(0, n-b.done)
	b.done += count
	return count
}

func (p *rotationPlan) prepareRewards(m build.Model, r *calculation.Result) {
	b := &p.fight.rewards
	b.main = m.MainGroup
	b.reprieve.distance = configured(m, "enemyDistance", 2)
	b.bloodDrops.prepare(m, r)
	b.slices.limit = math.Floor(configured(m, "dismemberKills", 0))
	b.kills.limit = max(b.slices.limit, min(1000, math.Floor(configured(m, "baseKills", 0))))
	b.infusions.prepare(m, r)
	for _, g := range p.manual {
		if g.index == b.main && g.bonus("VerisiumOnKill") > 0 {
			b.infusions.canDrop = true
		}
	}
	for _, g := range p.manual {
		p.prepareFireball(m, r, g)
		p.prepareWinds(r, g)
		for _, v := range g.children {
			b.shield = max(b.shield, v.shield)
		}
		if killSupport(g) {
			assumption(r, "support.kill", "Заданные убийства и расчленения относятся к основной группе. Они распределены по бою и срабатывают на её попаданиях. Эффекты на погибших врагах задаются условиями цели.")
		}
	}
}

func killSupport(g *damageGroup) bool {
	for _, key := range []string{"VerisiumOnKill", "EdgeMS", "FrenzyDismember", "CoatBlood", "CoatSand", "FieryDemiseMS", "BloodDropMS"} {
		if g.bonus(key) > 0 {
			return true
		}
	}
	for _, v := range g.children {
		if v.event == onDismember || v.qualify {
			return true
		}
	}
	return false
}

func (b *combatRewards) onHit(f *fight, g *damageGroup, hits float64) {
	b.wind.add(f, g, hits)
	b.hitShield(f, g)
	if g.index != b.main || g.automatic || b.kills.limit == 0 || b.landed.take(hits) == 0 {
		return
	}
	b.dismember(f, g, b.slices.due(f))
	n := b.kills.due(f)
	if n <= 0 {
		return
	}
	b.bloodDrops.drop(f.now, g, n)
	b.fire.start(f.now, f.seconds, g.bonus("FieryDemiseMS"), g.bonus("FieryDemiseFire"))
	b.blood = b.blood || g.bonus("CoatBlood") > 0
	b.sand = b.sand || g.bonus("CoatSand") > 0
	b.infusions.drop(f.now, g.bonus("DropDurationMS"), b.verisium.take(n*g.bonus("VerisiumOnKill")/100))
	for _, v := range g.children {
		if v.qualify {
			v.trigger(f, n)
		}
	}
}

func (b *combatRewards) dismember(f *fight, g *damageGroup, n float64) {
	if n <= 0 {
		return
	}
	if charges := n * g.bonus("FrenzyDismember"); charges > 0 {
		f.charges.grant(f.now, g, frenzy, charges)
		b.frenzies += charges
	}
	if cap := g.bonus("EdgeCap"); cap > 0 {
		if f.now >= b.edge.end {
			b.stacks = 0
		}
		b.stacks = min(cap, b.stacks+n)
		b.edgePeak = max(b.stacks, b.edgePeak)
		b.edge.start(f.now, f.seconds, g.bonus("EdgeMS"), b.stacks*g.bonus("EdgePhysical"))
	}
	for _, v := range g.children {
		if v.event == onDismember {
			v.trigger(f, n)
		}
	}
}

func (b *combatRewards) edgeAt(now float64) float64 { return b.edge.at(now) }

func (b *combatRewards) consumeBlood(stance bool) bool {
	if !b.blood || stance {
		return false
	}
	b.blood = false
	b.bloodUsed++
	return true
}
func (b *combatRewards) consumeSand(stance bool) bool {
	if !b.sand || stance {
		return false
	}
	b.sand = false
	b.sandUsed++
	return true
}

func (b *combatRewards) report(s map[string]float64) {
	for k, v := range map[string]float64{
		"BloodDropsGenerated": b.bloodDrops.generated, "BloodDropsCollected": b.bloodDrops.collected, "BloodDropRegenSeconds": b.bloodDrops.buff.uptime,
		"ReprieveUses": b.reprieve.uses, "ReprieveSlowSeconds": b.reprieve.slow.uptime, "FieryDemiseSeconds": b.fire.uptime,
		"Dismembers": b.slices.done, "FrenzyFromDismember": b.frenzies, "HonedEdgePeak": b.edgePeak, "HonedEdgeSeconds": b.edge.uptime,
		"BloodSoakedConsumed": b.bloodUsed, "SandIngrainedConsumed": b.sandUsed,
		"FireInfusionsConsumed": b.infusions.used, "VerisiumCollected": b.infusions.collected, "VerisiumConsumed": b.infusions.spent,
		"FireboltsLaunched": b.infusions.launched, "FireboltHits": b.infusions.hits,
		"StoredWindBlades": float64(len(b.wind.damage)), "SupportWindBladesActivated": b.wind.activated,
	} {
		if v > 0 {
			s[k] = v
		}
	}
}

const fireballID = "Metadata/Items/Gem/SkillGemFireball"

type fireSupply struct {
	delay                                        float64
	skip                                         bool
	pending                                      []float64
	verisiumLimit                                int
	canDrop                                      bool
	fire, used, spent, launched, hits, collected float64
	verisium                                     []float64
	limit                                        int
}

func (v *fireSupply) prepare(m build.Model, r *calculation.Result) {
	v.skip = m.Config["skipRemnants"].Value == "true"
	v.delay = configured(m, "pickupDelay", 0)
	base := configured(m, "baseInfusionLimit", 3) + r.Modifiers.Resolve("InfusionLimit", nil).Base
	v.limit = int(max(0, base+r.Stats["FireInfusionLimit"]))
	v.verisiumLimit = max(v.limit, int(base+max(r.Stats["ColdInfusionLimit"], r.Stats["LightningInfusionLimit"])))
	v.fire = min(float64(v.limit), math.Floor(configured(m, "fireInfusions", 0)))
	if m.Config["hasFireInfusion"].Value == "true" {
		v.fire = min(float64(v.limit), max(1, v.fire))
	}
}

func (v *fireSupply) expire(now float64) {
	for len(v.verisium) > 0 && v.verisium[0] <= now+timeEpsilon {
		v.verisium = v.verisium[1:]
	}
}

func (v *fireSupply) drop(now, ms, n float64) {
	if n <= 0 || v.skip || v.delay*1000 >= ms {
		return
	}
	for range int(n) {
		v.pending = append(v.pending, now+v.delay)
	}
	v.advance(now)
}

func (v *fireSupply) advance(now float64) {
	for len(v.pending) > 0 && v.pending[0] <= now+timeEpsilon {
		at := v.pending[0]
		v.pending = v.pending[1:]
		v.expire(at)
		if len(v.verisium) < v.verisiumLimit {
			v.verisium = append(v.verisium, at+20)
			v.collected++
		}
	}
	if now >= 20 {
		v.fire = 0
	}
	v.expire(now)

}

func (v *fireSupply) spend(now float64) bool {
	v.advance(now)
	if v.fire >= 1 {
		v.fire--
		v.used++
		return true
	}
	if len(v.verisium) == 0 {
		return false
	}
	v.verisium = v.verisium[1:]
	v.spent++
	return true
}

// Вторичный снаряд имеет тот же диапазон урона, но собственный множитель
// поджога. Лучи кольца не получают дополнительные снаряды основного умения.
func (p *rotationPlan) prepareFireball(m build.Model, r *calculation.Result, g *damageGroup) {
	if g.id != fireballID || g.bonus("KeepFireInfusion") > 0 {
		return
	}
	chains := clientmeta.Actions(g.id)
	if len(chains) != 1 || chains[0].Unused {
		return
	}
	a := chains[0].Root
	if len(a.Parts) != 3 || !a.Parts[0].Has("active_skill_consumes_a_fire_infusion") {
		return
	}
	part := a.Parts[2]
	if part.ID != "FireballSecondaryProjectilePlayer" || !part.Has("number_of_projectiles_cannot_be_modified") {
		return
	}
	if p.fight.rewards.infusions.fire <= 0 && !p.fight.rewards.infusions.canDrop {
		return
	}
	d := g.damage
	d.Target = singleTarget(d.Target)
	d.Mods = slices.Clone(d.Mods)
	d.Stats = maps.Clone(d.Stats)
	d.Stats["SupportLevel"] = max(d.Stats["EffectiveGemLevel"], float64(m.Groups[g.index-1].Gems[0].Level))
	d.Mods.Add("IgniteChance", modifier.More, part.Stats["active_skill_ignite_chance_+%_final"], part.ID)
	hit := &damageGroup{index: g.index, id: part.ID, damage: d, automatic: true, grantedAttack: true}
	n := part.Stats["base_number_of_projectiles"]
	v := &childAttack{hit: hit, event: onRing, projectiles: n, overlap: min(n, math.Floor(configured(m, "fireboltHits", 0)))}
	g.children = append(g.children, v)
	assumption(r, "support.fireball", "Попадания малыми снарядами задаются отдельно. Без заданного перекрытия кольцо поражает только другие цели. Сначала расходуется огненное насыщение, затем верисиевое.")
}

func (f *fight) burstFireball(g *damageGroup, factor float64) {
	if g.id != fireballID {
		return
	}
	for _, v := range g.children {
		if v.event != onRing || !f.rewards.infusions.spend(f.now) {
			continue
		}
		v.casts++
		f.rewards.infusions.launched += v.projectiles
		f.rewards.infusions.hits += v.overlap
		if ragingSource(g) {
			f.spiritsFromHits(g, v.overlap*v.hit.damage.ExpectedHits())
		}
		for range int(v.overlap) {
			f.extraStrike(v.hit, factor)
		}
	}
}

func (b *combatRewards) hitShield(f *fight, g *damageGroup) {
	if b.shield > 0 {
		b.shield -= g.damage.DirectHits()
		if b.shield <= 0 {
			f.childArmour(g, onShieldBreak)
		}
	}
}
