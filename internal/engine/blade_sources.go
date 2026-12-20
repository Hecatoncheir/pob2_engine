package engine

import (
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
	"slices"
	"strings"
)

const (
	earthrendAction    = "EarthrendPlayer"
	rainSteelAction    = "RainOfSteelPlayer"
	blackguardAction   = "WeaponmasterTriggeredBladePillarPlayer"
	frenzyPillarAction = "TriggeredBuriedBladeFromFrenzyChargePlayer"
	eruptionSupport    = "SupportBladeEruptionPlayer"
)

type bladeSource struct {
	owner, impact, beam                       *damageGroup
	count, contact, limit, rays               int
	duration, charged, interval, delay, bonus float64
	proc                                      remainder
	ready                                     float64
	automatic, explosion, inReach             bool
}

func pillarAttack(id string) bool { return id == earthrendAction || id == rainSteelAction }

func specialPillar(id string) bool { return id == blackguardAction || id == frenzyPillarAction }

func (p *rotationPlan) preparePillars(m build.Model, r *calculation.Result) {
	b := &p.fight.gems.pillars
	for _, g := range p.groups {
		if g.pillar == nil {
			g.pillar = linkedPillar(m, r, g)
		}
		if g.pillar != nil {
			b.sources = append(b.sources, g.pillar)
		}
	}
}

func linkedPillar(m build.Model, r *calculation.Result, g *damageGroup) *bladeSource {
	if g.automatic || g.minion {
		return nil
	}
	const path = "Metadata/Items/Gems/SupportGemBladeEruption"
	var id string
	switch {
	case g.series != nil && pillarAttack(g.series.id):
		id = g.id
	case g.bonus("BladeOnHit") > 0:
		id = path
	default:
		return nil
	}
	chain := clientmeta.Actions(id)
	if len(chain) != 1 || len(chain[0].Linked) != 1 {
		return nil
	}
	level := int(g.damage.Stats["EffectiveGemLevel"])
	if level <= 0 {
		level = m.Groups[g.index-1].Gems[0].Level
	}
	return newBladeSource(m, r, g, chain[0].Linked[0], level)
}

func newBladeSource(m build.Model, r *calculation.Result, g *damageGroup, a clientmeta.Action, level int) *bladeSource {
	v := &bladeSource{owner: g, count: 1, automatic: specialPillar(a.ID), explosion: a.ID == "TriggeredBladePillarOnHitPlayer"}
	hit := a.Parts[0]
	v.limit = max(1, int(hit.Value(level, "base_maximum_number_of_blade_pillars_allowed")+g.bonus("BuriedBladeLimit")))
	v.duration = sequenceDuration(g, hit, level)
	v.charged = g.damage.Mods.Resolve("SkillDuration", nil).Apply(hit.Value(level, "base_secondary_skill_effect_duration")/1000, modifier.Exact)
	v.bonus = g.bonus("BladeFontDamage")
	v.inReach = 10*configured(m, "buriedBladeDistance", 0) <= g.bonus("BladeFontRadius")
	v.impact = g
	if !v.automatic {
		v.impact = pillarPart(g, a, 0, level)
	}
	v.geometry(m, r)
	v.electric(m, r, a, level)
	return v
}
func (v *bladeSource) geometry(m build.Model, r *calculation.Result) {
	g := v.owner
	if g.series != nil && !v.explosion {
		switch g.series.id {
		case rainSteelAction:
			v.count = max(1, int(g.series.part.Value(g.series.level, "base_number_of_projectiles")+g.bonus("AdditionalProjectiles")))
		case earthrendAction:
			v.count = readyBlades(m, r)
		}
	}
	v.contact = min(v.count, int(configured(m, "bladeOverlaps", 1)))
	key := fmt.Sprintf("Group%dBlade", g.index)
	r.Stats[key+"Limit"] = float64(v.limit)
	r.Stats[key+"Hit"] = v.impact.damage.Stats["AverageDamage"]
	r.Stats[key+"Duration"] = v.duration
	assumption(r, key, "Появление клинков относится к завершению атаки. По умолчанию цель задевает один клинок. Для усиления в радиусе учитывается расстояние до клинков. При превышении предела исчезает старейший клинок.")
}

func readyBlades(m build.Model, r *calculation.Result) int {
	if m.Config["fromReadiedStance"].Value != "true" {
		return 1
	}
	if _, ok := m.Config["readyBladeCount"]; !ok {
		missing(r, "attack.earthrend", "Укажите число клинков вдоль разлома из стойки готовности. По умолчанию учитывается один клинок.")
	}
	return int(configured(m, "readyBladeCount", 1))
}

func pillarPart(g *damageGroup, a clientmeta.Action, i, level int) *damageGroup {
	a.Parts = a.Parts[i : i+1]
	if i > 0 {
		a.Tags = slices.DeleteFunc(slices.Clone(a.Tags), func(s string) bool { return s == "Melee" })
	}
	d := g.damage
	d.Mods = slices.DeleteFunc(slices.Clone(d.Mods), func(v modifier.Modifier) bool {
		return v.Stat == "Damage.attack" && g.series != nil && strings.HasSuffix(v.Source, "."+g.series.id)
	})
	d = partDamage(d, a, level)
	return &damageGroup{index: g.index, id: g.id, automatic: true, grantedAttack: true, damage: d, bladeBeam: i > 0, triggerSource: g}
}

func (v *bladeSource) electric(m build.Model, r *calculation.Result, a clientmeta.Action, level int) {
	v.delay = math.Inf(1)
	if len(a.Parts) < 2 {
		if m.Config["bladeBeamContact"].Value == "true" {
			warn(r, "blade.beam", "Для клинка от расхода заряда ярости в данных клиента нет отдельного урона луча.")
		}
		return
	}
	p := a.Parts[1]
	v.interval = p.Value(level, "blade_pillar_beam_frequency_ms") / 1000
	v.rays = int(p.Value(level, "blade_pillar_number_of_beams_to_create"))
	v.beam = pillarPart(v.owner, a, 1, level)
	if m.Config["bladeBeamContact"].Value == "true" && v.interval > 0 && v.rays > 0 {
		v.delay = configured(m, "bladeChargeDelay", 0)
		assumption(r, "blade.beam", "Зарядка от цепной молнии происходит через заданную задержку. Из одновременных лучей одного клинка по основной цели попадает один.")
	}
}

func (p *rotationPlan) finishPillars(r *calculation.Result) {
	for _, v := range p.fight.gems.pillars.sources {
		key := fmt.Sprintf("Group%dBlade", v.owner.index)
		r.Stats[key+"Hits"] = v.impact.strikes
		if v.beam != nil {
			r.Stats[key+"BeamHits"] = v.beam.strikes
		}
		for _, hit := range []*damageGroup{v.impact, v.beam} {
			if hit == nil || hit == v.owner || hit.strikes == 0 {
				continue
			}
			hit.rate = hit.strikes / p.fight.seconds
			p.groups = append(p.groups, hit)
		}
	}
}
