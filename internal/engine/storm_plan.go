package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Профиль хранит неизменную часть попадания. Недавние события, крит и
// сопротивление цели применяются отдельно в момент попадания.
type stormSkill struct {
	chaosInc, chaosPen float64
	*damageGroup
	prefix                                                           string
	level                                                            int
	lightning, cold, crit, critBonus, shock, shockDuration, exposure float64
	lightningInc, coldInc, castInc, pen, coldPen                     float64
	shockChance                                                      modifier.Amount
	ignoreCrit, noShock, wet, living, static                         bool
}

func stormProfile(g *damageGroup) *stormSkill {
	s, mods := g.damage.Stats, g.damage.Mods
	p := &stormSkill{damageGroup: g, level: int(s["EffectiveGemLevel"]), prefix: fmt.Sprintf("Group%d", g.index)}
	p.crit, p.critBonus = s["CritChance"]/100, s["CritBonus"]/100
	mean := 1 + p.crit*p.critBonus
	p.lightning, p.cold = s["LightningAverage"]/mean, s["ColdAverage"]/mean
	p.shock = mods.Resolve("ShockMagnitude", nil).Apply(clientmeta.Ailments().ShockPct, modifier.Exact)
	p.shockDuration = mods.Resolve("ShockDuration", nil).Apply(clientmeta.Ailments().ShockSeconds, modifier.Exact)
	p.shockChance = mods.Resolve("ShockChance", nil)
	p.exposure = mods.Resolve("ExposureEffect", nil).Apply(30, modifier.Exact)
	p.ignoreCrit = g.bonus("CritIgnoreLightning") > 0
	p.noShock = g.bonus("CannotShock") > 0
	p.wet = g.bonus("ShockDrenched") > 0
	p.living = g.bonus("LivingLimit") > 0
	p.static = g.bonus("StaticLimit") > 0
	for _, element := range []string{"lightning", "cold"} {
		scope := native.HitScope("spell", element)
		inc := 100 + mods.Resolve("Damage", scope).Increased
		pen := mods.Resolve("Penetration", scope).Base
		if element == "lightning" {
			p.lightningInc, p.pen = inc, pen
		} else {
			p.coldInc, p.coldPen = inc, pen
		}
	}
	chaos := native.HitScope("spell", "chaos")
	p.chaosInc = 100 + mods.Resolve("Damage", chaos).Increased
	p.chaosPen = mods.Resolve("Penetration", chaos).Base
	p.castInc = 100 + mods.Resolve("Speed", modifier.Scope{"spell": true}).Increased
	return p
}

type stormPlan struct {
	combatSchedule
	electrocution                    bool
	electrocutionThreshold           float64
	effectsByStat                    map[string]float64
	start                            fight
	rain, orb, storm, bolt           *stormSkill
	direct                           []*stormSkill
	living, static                   map[int]*stormSkill
	target                           native.Target
	stats                            map[string]float64
	mods                             modifier.List
	autoRefresh, outside, skipPickup bool
	rainCoverage                     float64
}

func (p *rotationPlan) needsStorms(m build.Model, r *calculation.Result) bool {
	for _, g := range p.groups {
		if g.id == orbID || g.id == rainID || g.id == stormID || g.bonus("LivingLimit") > 0 || g.bonus("StaticLimit") > 0 {
			return true
		}
	}
	if r.Modifiers.Resolve("BoltOnCrit", nil).Known {
		return true
	}
	if !r.Modifiers.Resolve("StormOnCrit", nil).Known || hasGroup(m, stormID) {
		return false
	}
	for _, g := range p.groups {
		if clientmeta.IsSpell(g.id) && g.damage.Stats["CritChance"] > 0 {
			if configured(m, "elementalStormLevel", 0) > 0 {
				return true
			}
			missingStormLevel(r)
			return false
		}
	}
	return false
}

func (p *rotationPlan) setupStorms(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, target native.Target) (*stormPlan, error) {
	if !p.needsStorms(m, r) || len(p.groups) == 0 {
		return nil, nil
	}
	plan := &stormPlan{
		electrocution:          r.Modifiers.Resolve("LightningElectrocution", nil).Known,
		electrocutionThreshold: configured(m, "electrocutionThreshold", 0),
		effectsByStat:          stormBonuses(r.Modifiers),
		target:                 target, start: *p.fight, stats: r.Stats, mods: r.Modifiers,
		living: map[int]*stormSkill{}, static: map[int]*stormSkill{},
		autoRefresh:  m.Config["singleOrbCast"].Value != "true",
		outside:      m.Config["outsideOrbs"].Value == "true",
		skipPickup:   m.Config["skipRemnants"].Value == "true",
		rainCoverage: configured(m, "rainCoverage", 100) / 100,
	}
	for _, g := range p.groups {
		if !plan.accept(g) {
			warn(r, "rotation.mixed", "Для смешанной ротации доступны только базовые попадания. Разряды сфер, печати, сгустки и срабатывания чар молнии не рассчитаны.")
			return nil, nil
		}
	}
	if mult := r.Stats["EnemyAilmentThresholdMultiplier"]; mult > 0 && plan.electrocutionThreshold > 0 {
		plan.electrocutionThreshold *= mult
		r.Stats["TargetElectrocutionThreshold"] = plan.electrocutionThreshold
	}
	if err := plan.schedule(ctx, c, m, r); err != nil {
		return nil, err
	}
	if err := plan.triggers(ctx, c, m, r); err != nil {
		return nil, err
	}
	return plan, nil
}

func (p *stormPlan) accept(g *damageGroup) bool {
	if p.start.hollowBell.hit == g {
		return true
	}
	if g.minion || g.casterSlot > 0 || g.damage.DotType != "" || !clientmeta.IsSpell(g.id) {
		return false
	}
	if g.automatic && g.id != stormID && g.id != boltID {
		return false
	}
	if !clientmeta.HasTag(g.id, "Lightning") || g.damage.Stats["LightningAverage"] <= 0 {
		return false
	}
	if g.bonus("Seals") > 0 && g.id != orbID {
		return false
	}
	skill := stormProfile(g)
	switch g.id {
	case stormID:
		if p.storm != nil {
			return false
		}
		p.storm = skill
	case boltID:
		if p.bolt != nil {
			return false
		}
		p.bolt = skill
	case orbID:
		if p.orb != nil {
			return false
		}
		p.orb = skill
	case rainID:
		if p.rain != nil {
			return false
		}
		p.rain = skill
	default:
		p.direct = append(p.direct, skill)
	}
	if skill.living {
		p.living[g.index] = supportSpell(skill, "LivingLightning", clientmeta.LivingHit(skill.level))
	}
	if skill.static {
		p.static[g.index] = supportSpell(skill, "StaticShocks", clientmeta.StaticHit(skill.level))
	}
	return true
}

func (p *stormPlan) triggers(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result) error {
	if p.storm != nil && !p.mods.Resolve("StormOnCrit", nil).Known {
		warn(r, "rotation.storm", "Для срабатывания «Стихийной бури» требуется «Зовущая бурю».")
		p.storm = nil
	}
	if p.bolt != nil && !p.mods.Resolve("BoltOnCrit", nil).Known {
		p.bolt = nil
	}
	if p.mods.Resolve("StormOnCrit", nil).Known && !hasGroup(m, stormID) {
		var err error
		p.storm, err = p.grantedStorm(ctx, c, m, r)
		if err != nil {
			return err
		}
	}
	if p.bolt != nil || hasGroup(m, boltID) || !p.mods.Resolve("BoltOnCrit", nil).Known {
		return nil
	}
	level := int(p.mods.Resolve("GrantedLightningBolt", nil).Base)
	if level < 1 || level > 40 {
		warn(r, "rotation.bolt", "Для срабатывания разряда нужен уровень дарованного умения Lightning Bolt.")
		return nil
	}
	var err error
	p.bolt, err = p.granted(ctx, c, m, r, boltID, "Lightning Bolt", "ChoirBolt", level)
	return err
}

func (p *stormPlan) grantedStorm(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result) (*stormSkill, error) {
	level := int(configured(m, "elementalStormLevel", 0))
	if level < 1 || level > 40 {
		missingStormLevel(r)
		return nil, nil
	}
	return p.granted(ctx, c, m, r, stormID, "Elemental Storm", "ElementalStorm", level)
}

func missingStormLevel(r *calculation.Result) {
	diagnostic(r, "missing", "rotation.storm", "Укажите уровень дарованной «Стихийной бури» в условиях или группе умений для расчёта срабатываний.")
}

func (p *stormPlan) granted(ctx context.Context, c *Calculator, m build.Model, r *calculation.Result, id, name, prefix string, level int) (*stormSkill, error) {
	gem := build.Gem{ID: id, Name: name, Enabled: true, Level: level}
	m.Groups = append(slices.Clone(m.Groups), build.Group{Enabled: true, Gems: []build.Gem{gem}})
	skill, err := c.secondary(ctx, m, len(m.Groups))
	if err != nil {
		return nil, err
	}
	if skill.Stats["LightningAverage"] <= 0 {
		warn(r, "rotation."+prefix, "В каталоге нет диапазона урона "+name+" для заданного уровня.")
		return nil, nil
	}
	g := stormProfile(&damageGroup{automatic: true, id: id, damage: native.SkillDamage{Stats: skill.Stats, Mods: skill.Modifiers, Target: p.target}})
	g.prefix = prefix
	return g, nil
}

func hasGroup(m build.Model, id string) bool {
	return slices.ContainsFunc(m.Groups, func(g build.Group) bool { return len(g.Gems) > 0 && g.Gems[0].ID == id })
}

// У дарованных поддержкой чар собственная база, а не урон родительского
// попадания. Усилители конкретного активного камня на них не переносятся.
func supportSpell(parent *stormSkill, name string, v [3]float64) *stormSkill {
	mods := slices.DeleteFunc(slices.Clone(parent.damage.Mods), func(m modifier.Modifier) bool {
		return strings.HasPrefix(m.Source, "gem.") || m.Stat == "Seconds" || strings.HasPrefix(m.Stat, "DamageMin.") || strings.HasPrefix(m.Stat, "DamageMax.")
	})
	mods.Add("Seconds", modifier.Base, 1, name)
	aux := calculation.Result{Stats: map[string]float64{}, Modifiers: mods}
	addGemDamage(&aux, []any{"lightning", v[0], v[1]}, name)
	aux.Modifiers.Add("CritChance", modifier.Base, v[2], name)
	if name == "StaticShocks" {
		aux.Modifiers.Add("CannotShock", modifier.Base, 1, name)
	}
	hit, err := combinedHit(&aux, "spell", "lightning")
	if err != nil {
		return nil
	}
	if _, ok := aux.Stats["LightningAverage"]; !ok {
		aux.Stats["LightningAverage"] = hit.Average
	}
	if threshold, ok := parent.damage.Stats["LowManaThreshold"]; ok {
		aux.Stats["LowManaThreshold"] = threshold
		aux.Stats["ConduitActive"] = parent.damage.Stats["ConduitActive"]
		conduitHit(&aux, "spell")
	}
	aux.Stats["CritChance"], aux.Stats["CritBonus"] = hit.CritChance, hit.CritBonus
	aux.Stats["EffectiveGemLevel"] = float64(parent.level)
	g := &damageGroup{index: parent.index, id: name, automatic: true, damage: native.SkillDamage{Stats: aux.Stats, Mods: aux.Modifiers, Target: parent.damage.Target}}
	profile := stormProfile(g)
	profile.prefix = name
	return profile
}

// Объединяем эффекты до симуляции, независимо от источника модификатора.
func stormBonuses(mods modifier.List) map[string]float64 {
	v := map[string]float64{}
	for _, id := range []string{"AdditionalRemnant", "DoubleRemnant", "LightningInfusionLimit", "RemnantEcho", "RecentRemnantLife", "RecentRemnantMana"} {
		v[id] = mods.Resolve(id, nil).Base
	}
	for _, id := range []string{"InfusionDuration", "RecentCritSpell", "RecentInfusionSpell", "RecentShockElemental", "RecentCritCast", "RecentShockMana"} {
		v[id] = mods.Resolve(id, nil).Increased
	}
	v["BaseManaRegen"] = mods.Resolve("ManaRegenRate", nil).Base
	return v
}
