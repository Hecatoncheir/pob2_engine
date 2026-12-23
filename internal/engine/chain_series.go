package engine

import (
	"context"
	"fmt"
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type sequenceState struct {
	bloodMark                                 *actionSeries
	kills                                     bool
	frozenUntil, freezeReady                  float64
	active                                    []*actionSeries
	ward, capacity, regen, last, spent, short float64
}

type actionSeries struct {
	field        caltropField
	plunge       *bladeChannel
	predator     *wolfHunt
	reaction     *reactionState
	mortar       *mortarState
	creature     *creature
	impactOffset float64
	passiveOnly  bool
	frozen       bool
	grantState
	chainBuff
	stormEnds                         []float64
	explosionDelay, rollTime, contact float64
	credit                            remainder
	sequence
	kind                                        string
	owner                                       *damageGroup
	hits                                        []*damageGroup
	duration, interval, expires, delay, overlap float64
	next, period, death, sand, spent, freeze    float64
	cross, ground                               bool
	stock                                       useStock
	cooldown                                    map[string]float64
}

func (rule sequenceRule) hitKind() string {
	if rule.weapon == "crossbow" || rule.kind == "volcano" || rule.kind == "blades" {
		return "projectileAttack"
	}
	return "melee"
}

func sequenceKind(q sequence, rule sequenceRule) string {
	if v := q.granted(); v != "" {
		return v
	}
	return rule.kind
}

func (p *rotationPlan) addSequence(m build.Model, r *calculation.Result, g *damageGroup) {
	gem := m.Groups[g.index-1].Gems[0]
	q := g.socketSequence(gem)
	rule := attackSequences[q.Root.ID]
	if q.Root.Has("HasReservation") && !spiritAvailable(r, g.index) {
		return
	}
	a := &actionSeries{sequence: q, kind: sequenceKind(q, rule), owner: g}
	a.configure(m)
	if a.specialAttack(m, r) {
		p.registerSequence(g, a, r)
		return
	}
	a.prepareBuff(m)
	if g.damage.Stats["ChainGranted"] > 0 {
		a.prepareGrant(m, r)
		if !p.planGranted(m, r, a) {
			return
		}
	}
	if q.Root.Kind == "warcry" {
		g.charge.Kind = "warcry"
	}
	if a.granted() == "" && !a.parts(r) {
		return
	}
	a.prepareSpecial(m)
	p.registerSequence(g, a, r)
}

func (a *actionSeries) specialAttack(m build.Model, r *calculation.Result) bool {
	if a.kind == "plunge" {
		a.preparePlunge(m, r)
		return true
	}
	if !a.prepareReaction(m, r) {
		return false
	}
	if a.kind == "pounce" {
		a.prepareHunt(m, r)
	}
	return true
}

func (a *actionSeries) configure(m build.Model) {
	d := a.owner.damage
	a.sand = d.Stats["TimeInfusedSand"]
	a.rollTime = max(0, configured(m, "dodgeRollSeconds", .5))
	a.contact = max(0, configured(m, "caltropContactSeconds", 0))
	a.impactOffset = max(0, configured(m, "chainImpactOffset", 0)) * 10
	a.explosionDelay = max(0, configured(m, "ballistaExplosionSeconds", 0))
	a.cross = m.Config["throughVoltaicBarrier"].Value == "true"
	a.ground = m.Config["onJaggedGround"].Value == "true"
	a.overlap = max(1, math.Floor(configured(m, "chainProjectiles", 1)))
	a.death = configured(m, "shadeLifetime", 0)
	if rate := configured(m, "dodgeRollsPerSecond", 0); rate > 0 && (a.kind == "shade" || a.kind == "caltrops" || a.kind == "copy") {
		a.period = 1 / min(rate, 10)
		a.next = a.period
	}
	if cd := a.Linked[0].Cooldown[a.level]; cd[0] > 0 && cd[1] > 0 {
		a.stock.stock = cd[0]
		rate := effectRecovery(d.Mods, a.Linked[0], a.quality, nil)
		a.cooldown = map[string]float64{"StoredUses": float64(cd[0]), "Cooldown": float64(cd[1]) / 1000 / max(.01, rate)}
	}
	a.timing()
	a.prepareCaltrops()
}

func (a *actionSeries) timing() {
	duration := a.root("base_skill_effect_duration")
	switch a.kind {
	case "totem":
		duration = a.root("base_totem_duration")
		a.interval = a.owner.damage.Stats["TotemAttackSeconds"]
		a.delay = a.child("siege_cascade_fall_time_ms") / 1000
	case "storm":
		duration = a.child("base_skill_effect_duration")
		tick := a.child("lightning_storm_hit_frequency_ms")
		a.delay = tick / 1000
		if tick > 0 {
			a.interval = a.delay * max(1, math.Ceil(a.child("lightning_storm_hit_prevention_duration_ms")/tick))
		}
	case "volcano":
		a.interval = a.root("ice_volcano_fires_projectiles_every_x_ms") / 1000
		a.delay = a.child("base_skill_detonation_time") / 1000
	case "wall":
		a.interval = a.root("voltaic_barrier_damage_interval_ms") / 1000
	case "blades":
		a.delay = a.child("rain_of_blades_fall_delay_ms") / 1000
	case "shade", "caltrops":
		duration = a.child("base_skill_effect_duration")
	}
	a.duration = a.owner.damage.Mods.Resolve("SkillDuration", nil).Apply(duration/1000, modifier.Exact)
}

func (a *actionSeries) parts(r *calculation.Result) bool {
	a.addHits(a.Root)
	for _, child := range a.Linked {
		a.addHits(child)
	}
	required := 2
	if a.kind == "wolf" {
		required = 4
	}
	switch a.kind {
	case "moon", "totem", "shade", "caltrops", "blades", "staff", "winds", "shock", "infernal", "intimidate", "fortify":
		required = 1
	}
	if len(a.hits) < required {
		warn(r, fmt.Sprintf("gem.%d.sequence", a.owner.index), "Нет шкалы урона одного из связанных действий для выбранного уровня.")
		return false
	}
	return true
}

func (a *actionSeries) addHits(effect clientmeta.Action) {
	if !effect.Has("Attack") || effect.ID == "GravenStakesAmmoPlayer" {
		return
	}
	wolfMelee := effect.Has("Wolf") && effect.Has("Melee")
	for _, part := range effect.Parts {
		if part.Damage[a.level] <= 0 {
			continue
		}
		effect.Parts = []clientmeta.Part{part}
		d := a.attackPart(effect, part)
		hit := &damageGroup{id: part.ID, index: a.owner.index, damage: d, automatic: true, grantedAttack: true,
			wolfMelee: wolfMelee}
		a.hits = append(a.hits, hit)
	}
}

func (a *actionSeries) attackPart(effect clientmeta.Action, part clientmeta.Part) native.SkillDamage {
	base := a.owner.damage
	if a.kind == "fortify" {
		base = a.shieldBase(base)
	}
	d := partDamage(base, effect, a.level)
	d.Stats["AttackDamagePct"] = part.Damage[a.level] / 100
	d.Stats["SequencePart"] = 1
	if effect.ID == "ArtilleryBallistaProjectilePlayer" && !d.Mods.Resolve("CannotPin", nil).Known {
		d.Stats["CanPin"] = 1
	}
	a.impactRadius(d.Stats, effect, part)
	if a.kind == "prey" && effect.ID != a.Root.ID {
		d.Stats["HitChance"] = 100
		d.Target.Armour = 0
		d.Target.Resist = maps.Clone(d.Target.Resist)
		delete(d.Target.Resist, "Physical")
	}
	return d
}

func (f *fight) spendSequenceWard(amount float64) bool {
	if amount <= 0 {
		return true
	}
	v := &f.chainState
	pool := v.pool(f)
	if *pool+timeEpsilon < amount {
		v.short++
		return false
	}
	*pool = max(0, *pool-amount)
	v.spent += amount
	return true
}

func (v *sequenceState) pool(f *fight) *float64 {
	if f.defence != nil {
		return &f.defence.series.ward
	}
	v.ward = refillWard(v.ward, v.capacity, (f.now-v.last)*v.regen)
	v.last = f.now
	return &v.ward
}

func (f *fight) reportSequences(s map[string]float64) {
	v := &f.chainState
	if v.spent > 0 || v.short > 0 || s["WardFromRemnants"] > 0 || s["LeylineWardSpent"] > 0 {
		s["SkillWardSpent"], s["SkillWardMisses"] = v.spent, v.short
		s["RotationWardRemaining"] = *v.pool(f)
	}
	for _, a := range v.active {
		key := fmt.Sprintf("Group%d", a.owner.index)
		s[key+"ChainDuration"] = a.duration
		s[key+"ChainInterval"] = a.interval
		s[key+"ChainDelay"] = a.delay
		if a.cooldown != nil {
			s[key+"ChainCooldown"] = a.cooldown["Cooldown"]
		}
		a.reportMortar(s, key)
		a.reportReaction(s, key)
		a.reportBuff(s, key)
		a.reportGrant(s, key)
		for _, hit := range a.hits {
			s[key+hit.id+"Strikes"] += hit.strikes
		}
		if a.spent > 0 {
			s[key+"SandSpent"] = a.spent
			s[key+"TimeFreezeSeconds"] = a.freeze
		}
	}
}

func (p *rotationPlan) planSequence(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, g *damageGroup) error {
	switch g.id {
	case frostflameID, chargedflameID:
		p.planBlueFlame(m, r, g)
		return nil
	case corpseCloudID:
		p.planCorpseCloud(m, r, g)
		return nil
	case mortarID:
		return p.planMortar(ctx, c, m, r, g)
	case weaverID:
		return p.planWeaver(ctx, c, m, r, g)
	}
	p.addSequence(m, r, g)
	return nil
}

func (p *rotationPlan) registerSequence(g *damageGroup, a *actionSeries, r *calculation.Result) {
	g.sequence = a
	for _, hit := range a.hits {
		if hit.automatic && hit.grantedAttack && !hit.minion {
			hit.triggerSource = g
		}
	}
	v := &p.fight.chainState
	v.capacity, v.regen = r.Stats["MaxRunicWard"], r.Stats["RunicWardRegen"]
	v.ward = v.capacity
	v.active = append(v.active, a)
	if a.kind == "mark" {
		v.bloodMark = a
	}
	v.kills = v.kills || a.kind == "infernal"
	p.groups = append(p.groups, g)
	p.groups = append(p.groups, a.hits...)
	if !a.passiveOnly && a.kind != "shade" && a.kind != "caltrops" && a.kind != "copy" {
		p.manual = append(p.manual, g)
		p.fight.independent = true
	}
}
