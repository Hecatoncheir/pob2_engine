package engine

import (
	"context"
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const ragingSpiritsID = "Metadata/Items/Gem/SkillGemRagingSpirits"

type ragingSpirits struct {
	meta             spiritSource
	approach, escape float64
	escaping         bool
	replace          bool
	replaced         int
	radius, extra    float64
	windows          witherWindow
	casts            map[*damageGroup]ragingCast
	hit              *damageGroup
	summoned         float64
	limit, perCast   int
	duration, step   float64
	credit           remainder
}

type ragingCast struct{ use, made float64 }

func (p *rotationPlan) collectRagingSpirits(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, target native.Target, index int) error {
	group, _, err := c.evaluateGroup(ctx, m, r, target, index)
	if err != nil || !spiritAvailable(r, index) {
		return err
	}
	if p.fight.gems.raging != nil {
		warn(r, ragingSpiritsID, "Учтена только первая группа неистовых духов.")
		return nil
	}
	gem := m.Groups[index-1].Gems[0]
	if level := int(group.damage.Stats["EffectiveGemLevel"]); level > 0 {
		gem.Level = level
	}
	if quality := int(group.damage.Stats["EffectiveGemQuality"]); quality > 0 {
		gem.Quality = quality
	}
	chains := clientmeta.Actions(gem.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return nil
	}
	a := chains[0].Root
	part := a.Parts[0]
	limit := part.Value(gem.Level, "base_number_of_raging_spirits_allowed") + a.QualityBonus(gem.Quality, "base_number_of_raging_spirits_allowed")
	limit += group.bonus("RagingSpiritLimit") + group.bonus("TemporaryMinionLimit")
	hit := ragingAttack(m, &group, gem, part)
	if hit == nil {
		warn(r, ragingSpiritsID, "Нет параметров атаки духа для выбранного уровня приспешника.")
	}
	p.fight.gems.raging = &ragingSpirits{
		hit: hit, limit: int(math.Floor(limit)), duration: group.damage.Stats["SkillEffectSeconds"],
		perCast: int(part.Value(gem.Level, "skill_raging_spirits_max_per_action")),
		step:    part.Value(gem.Level, "skill_raging_spirit_per_x_radius"),
	}
	if hit != nil {
		p.groups = append(p.groups, hit)
		hit.describeSpirit(r, gem.Level)
	}
	p.fight.gems.raging.setupSources(m, r)
	p.fight.gems.raging.setupApproach(m, r, group.damage.Mods)
	assumption(r, ragingSpiritsID, "Область и снаряды делят предел призыва. Для каждого призыва расстояние задано в момент появления. Дух преследует цель по прямой и может следовать за ней во время атак. Отсчёт интервала атаки начинается при входе в радиус удара. Базовый шанс критического удара принят равным 5 %.")
	return nil
}

func (g *damageGroup) describeSpirit(r *calculation.Result, level int) {
	r.Stats["RagingSpiritGemLevel"] = float64(level)
	r.Stats["RagingSpiritLevel"] = g.damage.Stats["RagingSpiritLevel"]
	r.Stats["RagingSpiritHitBeforeDefence"] = g.actor.average
	if radius := g.damage.Stats["MinionSplashRadiusMetres"]; radius > 0 {
		r.Stats["RagingSpiritSplashRadiusMetres"] = radius
		r.Stats["RagingSpiritSplashHitBeforeDefence"] = g.actor.average
	}
}

func ragingAttack(m build.Model, owner *damageGroup, gem build.Gem, part clientmeta.Part) *damageGroup {
	profile := clientmeta.RagingSpirit()
	level := int(configured(m, "minionLevel", float64(clientmeta.Summons().Levels[gem.Level])))
	if m.Groups[owner.index-1].MinionLevel > 0 {
		level = m.Groups[owner.index-1].MinionLevel
	}
	if level < 1 || level > len(clientmeta.Summons().Damage) {
		return nil
	}
	owner.damage.Stats["RagingSpiritLevel"] = float64(level)
	owner.damage.Mods = slices.Clone(owner.damage.Mods)
	owner.damage.Mods.Add("MinionAttackSpeed", modifier.More, profile.AttackSpeedMore, ragingSpiritsID)
	skill := profile.Basic
	skill.Stats = maps.Clone(skill.Stats)
	skill.Stats["active_skill_base_physical_damage_%_to_convert_to_fire"] = part.Value(gem.Level, "minion_skill_physical_damage_%_to_convert_to_fire")
	actor := creature{level: level, more: 1, profile: clientmeta.Companion{DamagePct: profile.DamagePct, AttackMS: profile.AttackMS}}
	return &damageGroup{id: ragingSpiritsID, index: owner.index, minion: true, automatic: true, damage: owner.damage, actor: actor.newHit(m, owner, skill)}
}

func ragingSource(g *damageGroup) bool {
	return !g.automatic && !g.minion && clientmeta.HasTag(g.id, "Spell") && clientmeta.HasTag(g.id, "Fire")
}

func (f *fight) ragingAreaCast(g *damageGroup) {
	v := f.gems.raging
	if v == nil || !ragingSource(g) || !clientmeta.HasTag(g.id, "Area") || v.step <= 0 {
		return
	}
	radius, ok := g.damage.Stats["SkillRadius"]
	if !ok {
		radius = v.radius
	}
	v.summon(f, g, int(math.Floor(radius/v.step)))
}

func (f *fight) ragingProjectileHit(g *damageGroup) {
	v := f.gems.raging
	if v == nil || !ragingSource(g) || !clientmeta.HasTag(g.id, "Projectile") {
		return
	}
	hits := g.damage.ExpectedHits()
	if v.extra > 0 {
		if v.meta.extraUses == nil {
			v.meta.extraUses = make(map[*damageGroup]float64)
		}
		if use, ok := v.meta.extraUses[g]; !ok || use != g.uses {
			v.meta.extraUses[g] = g.uses
			hits += v.extra
		}
	}
	f.spiritsFromHits(g, hits)
}
func (f *fight) spiritsFromHits(g *damageGroup, hits float64) {
	v := f.gems.raging
	if v == nil || hits <= 0 {
		return
	}
	remaining := v.perCast
	if cast, ok := v.casts[g]; ok && cast.use == g.uses {
		remaining -= int(cast.made)
	}
	if remaining <= 0 {
		return
	}
	v.windows.advance(f.now)
	if (!v.replace && len(v.windows.ends) >= v.limit) || v.duration <= 0 {
		return
	}
	count := int(v.credit.take(min(float64(remaining), hits)))
	if count == 0 {
		return
	}
	v.summon(f, g, count)
}

func (v *ragingSpirits) summon(f *fight, g *damageGroup, count int) {
	if count <= 0 || v.duration <= 0 {
		return
	}
	if v.casts == nil {
		v.casts = make(map[*damageGroup]ragingCast)
	}
	cast := v.casts[g]
	if cast.use != g.uses {
		cast = ragingCast{use: g.uses}
	}
	v.windows.advance(f.now)
	count = min(count, max(0, v.perCast-int(cast.made)), v.limit)
	free := max(0, v.limit-len(v.windows.ends))
	if v.replace {
		v.replaced += max(0, count-free)
	} else {
		count = min(count, free)
	}
	for range count {
		v.windows.apply(f.now, v.duration, v.limit)
	}
	v.scheduleAttacks(f, count)
	cast.made += float64(count)
	v.casts[g] = cast
	v.summoned += float64(count)
}

func (v *ragingSpirits) scheduleAttacks(f *fight, count int) {
	if v.hit == nil || count <= 0 || v.hit.actor.interval <= 0 {
		return
	}
	end := f.now + v.duration
	if v.escaping {
		end = min(end, f.now+v.escape)
	}
	for at := f.now + v.approach + v.hit.actor.interval; at+timeEpsilon < end && at <= f.seconds+timeEpsilon; at += v.hit.actor.interval {
		f.queueAttack(scheduledAttack{hit: v.hit, at: at, factor: float64(count), lastSpirit: v.summoned + float64(count)})
	}
}

func (v *ragingSpirits) report(s map[string]float64, seconds float64) {
	v.windows.advance(seconds)
	s["RagingSpiritsSummoned"] = v.summoned
	s["RagingSpiritsReplaced"] = float64(v.replaced)
	s["RagingMetaCasts"] = v.meta.caster.uses
	s["RagingMetaSummoned"] = v.meta.summoned
	s["RagingSpiritsFinal"] = float64(len(v.windows.ends))
	s["RagingSpiritsPeak"] = float64(v.windows.peak)
	s["RagingSpiritsMean"] = v.windows.area / seconds
	s["RagingSpiritsLimit"] = float64(v.limit)
	s["RagingSpiritsDuration"] = v.duration
	if v.hit != nil {
		s["RagingSpiritAttacks"] = v.hit.strikes
		s["RagingSpiritAttackInterval"] = v.hit.actor.interval
	}
}
