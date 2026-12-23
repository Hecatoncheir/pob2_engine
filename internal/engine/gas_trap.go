package engine

import (
	"maps"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func elementalTrap(r *calculation.Result, a clientmeta.Action, g build.Gem, source string) {
	p := a.Parts[0]
	if a.ID == "FireTrapPlayer" {
		key := "active_skill_ignite_effect_+%_final"
		r.Modifiers.Add("IgniteChance", modifier.More, p.Stats["active_skill_ignite_chance_+%_final"], source)
		r.Modifiers.Add("IgniteMagnitude", modifier.More, p.Stats[key]+float64(g.Quality)*a.Quality[key]/1000, source)
		if r.Modifiers.Resolve("ExposureOnIgniteMS", nil).Known {
			assumption(r, source, "Восприимчивость от поджога оценена для следующих попаданий ловушек. Базовое снижение сопротивления огню принято за 30%, время взято из камня.")
		}
		return
	}
	explosion := strings.TrimSuffix(a.ID, "Player") + "GasExplosionPlayer"
	if !p.Has("display_skill_poisons_without_hit") || !p.Has("display_statset_no_hit_damage") || len(a.Parts) != 2 || a.Parts[1].ID != explosion || a.Parts[1].Damage[g.Level] <= 0 {
		warn(r, source, "Неизвестны параметры ядовитого облака и его взрыва.")
		delete(r.Stats, "LinkedLevel")
		return
	}
	if a.ID == releaseToxinsAction {
		toxinCloudStats(r, g, a, source)
	}
	r.Modifiers.Add("PoisonMagnitude", modifier.More, float64(g.Quality)*a.Quality["active_skill_poison_effect_+%_final"]/1000, source)
	r.Stats["GasSeconds"] = r.Modifiers.Resolve("SkillDuration", nil).Apply(p.Stats["base_skill_effect_duration"]/1000, modifier.Exact)
	r.Stats["GasExplosionFlammabilityMorePct"] = a.Parts[1].Stats["active_skill_ignite_chance_+%_final"]
	r.Stats["GasExplosionAttackPct"] = a.Parts[1].Damage[g.Level] / 100
	assumption(r, source, "Цель находится в облаке до взрыва или рассеивания. Время перекрывающихся облаков для одного яда не суммируется. Взрыв требует отдельного детонатора.")
}

// Периодическое действие облака не считается ударом. Для яда берём
// физическую и хаотическую части, без меткости и критического удара.
func cloudDamage(g *damageGroup, h linkedHit) float64 {
	a := g.link.hit
	h.opening = false
	h.lucky = 0
	d := h.hit(g.damage, a, a.Parts[0])
	return d.CloudPoison()
}

type cloudTime struct {
	last, until, damage, seconds, explosions float64
}

func (c *cloudTime) advance(now float64) {
	dt := max(0, min(c.until, now)-c.last)
	c.seconds += dt
	c.last = now
}

func (f *fight) createCloud(g *damageGroup, h linkedHit, weight float64) {
	c := &g.link.cloud
	c.advance(f.now)
	c.until = f.now + g.damage.Stats["GasSeconds"]
	g.timedPoison = true
	p := f.poison
	p.advance(f.now)
	p.clouds = append(p.clouds, gasCloud{owner: g, trap: &h, start: f.now, end: c.until, dps: cloudDamage(g, h), weight: weight})
	f.startVipers(g)
}

// Один детонатор забирает только облака, существовавшие до этого события.
func (f *fight) explodeClouds() {
	p := f.poison
	if p == nil || len(p.clouds) == 0 {
		return
	}
	p.advance(f.now)
	pending := p.clouds
	p.clouds = nil
	for _, cloud := range pending {
		f.explodeCloud(cloud)
	}
}

func (f *fight) explodeCloud(cloud gasCloud) {
	g := cloud.owner
	if cloud.trap != nil {
		c := &g.link.cloud
		c.advance(f.now)
		c.until = f.now
		c.explosions += cloud.weight
		f.linkedStrike(g, *cloud.trap, 1, cloud.weight)
		return
	}
	explosion := g.gas.explosion
	contact := f.now+timeEpsilon >= cloud.contact
	blast := func(f *fight) {
		explosion.casts += cloud.weight
		if contact {
			f.extraStrike(explosion.hit, cloud.weight)
		}
	}
	if g.gas.delay > 0 {
		f.queueAttack(scheduledAttack{at: f.now + g.gas.delay, event: blast})
		return
	}
	blast(f)
}

func (f *fight) igniteExposure(d native.SkillDamage, prior float64) {
	ms := d.Mods.Resolve("ExposureOnIgniteMS", nil).Base
	if ms <= 0 {
		if f.hazards.trackIgnition {
			f.recordBurn(d, prior)
		}
		return
	}
	chance, duration := d.IgniteWindow(prior)
	if chance <= 0 || duration <= 0 {
		return
	}
	h := &f.hazards
	h.burns = append(h.burns, burnWindow{f.now + duration, chance})
	h.exposures = append(h.exposures, burnWindow{f.now + ms/1000, chance})
}

func (f *fight) fireExposure(d native.SkillDamage) native.SkillDamage {
	if len(f.hazards.exposures) == 0 || d.Stats["FireAverage"] <= 0 {
		return d
	}
	none := 1.0
	live := f.hazards.exposures[:0]
	for _, w := range f.hazards.exposures {
		if w.expires > f.now+1e-9 {
			live = append(live, w)
			none *= 1 - w.chance
		}
	}
	f.hazards.exposures = live
	pct := d.Mods.Resolve("ExposureEffect", nil).Apply(30, modifier.Exact)
	delta := max(0, pct-d.Target.ExposurePct) * (1 - none)
	if delta > 0 {
		resist := map[string]float64{}
		maps.Copy(resist, d.Target.Resist)
		resist["Fire"] -= delta
		d.Target.Resist = resist
	}
	return d
}
