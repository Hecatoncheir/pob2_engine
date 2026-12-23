package engine

import (
	"fmt"
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type gasSource struct {
	contactDelay                                            float64
	delay                                                   float64
	burning                                                 bool
	explosion                                               *childAttack
	unconditional                                           bool
	rate                                                    float64
	duration, perPoison, areaPerPoison, radius, growth, cap float64
	spawned, peakArea                                       float64
}
type gasCloud struct {
	contact                       float64
	owner                         *damageGroup
	trap                          *linkedHit
	end, start, weight, dps, area float64
}

func acidStats(r *calculation.Result, source string, g build.Gem, a clientmeta.Action) {
	if len(a.Parts) != 3 || a.Parts[1].Damage[g.Level] <= 0 || a.Parts[2].Damage[g.Level] <= 0 || !a.Parts[1].Has("display_skill_poisons_without_hit") {
		warn(r, source, "Нет данных об отравлении облаком смеси и его взрыве.")
		return
	}
	r.Stats["AcidLevel"] = float64(g.Level)
	r.Stats["AcidCloudAttackPct"] = a.Parts[1].Damage[g.Level] / 100
	r.Stats["AcidExplosionAttackPct"] = a.Parts[2].Damage[g.Level] / 100
	assumption(r, source+".acid", "Бросок по отравленной цели обновляет срок обычных ядов и превращает их в некротические. Цель остаётся в газе до рассеивания или подрыва. Шансы усредняются. Начальным ядам без источника не приписывается урон.")
}

func stealthPoison(m build.Model, g *damageGroup) bool {
	return m.Config["inStealth"].Value == "true" && g.damage.Mods.Resolve("AmbushPoison", nil).Base > 0
}

func (f *fight) preparePoison(m build.Model, groups []*damageGroup) {
	for _, g := range groups {
		s := g.damage.Stats
		switch {
		case s["AcidLevel"] > 0:
			g.prepareAcid(int(s["AcidLevel"]))
		case s["PoisonArrowLevel"] > 0 || s["GasGrenadeLevel"] > 0:
			g.preparePoisonCloud(int(max(s["PoisonArrowLevel"], s["GasGrenadeLevel"])))
		case s["GasSeconds"] <= 0 && g.shattering == nil && !stealthPoison(m, g):
			continue
		}
		if g.gas != nil && g.gas.explosion != nil {
			g.gas.explosion.hit.triggerSource = g
		}
		f.poison = &poisonSeries{}
	}
	if f.poison == nil {
		return
	}
	f.poison.throughGas = m.Config["projectilesThroughGas"].Value == "true"
	initial := configured(m, "targetPoisonStacks", 0)
	if m.Config["enemyPoisoned"].Value == "true" {
		initial = max(1, initial)
	}
	duration := clientmeta.Ailments().PoisonSeconds
	f.poison.add(nil, native.PoisonHit{Seconds: duration, Limit: initial}, initial)
}

func (g *damageGroup) setConcoctionRange(s map[string]float64, level int) {
	parts := clientmeta.Actions(g.id)[0].Root.Parts
	s["WeaponPhysicalMin"] = parts[0].Value(level, "main_hand_weapon_minimum_physical_damage")
	s["WeaponPhysicalMax"] = parts[0].Value(level, "main_hand_weapon_maximum_physical_damage")
}
func (g *damageGroup) prepareAcid(level int) {
	parts := clientmeta.Actions(g.id)[0].Root.Parts
	d := g.damage
	d.Stats = maps.Clone(d.Stats)
	g.setConcoctionRange(d.Stats, level)
	cloud := parts[1].Stats
	part := parts[2]
	a := clientmeta.Action{ID: part.ID, Kind: "attack", Parts: []clientmeta.Part{part}, Tags: []string{"Attack", "Area", "Hit"}}
	hit := &damageGroup{index: g.index, id: part.ID, automatic: true, grantedAttack: true, life: g.life, mana: g.mana, damage: childDamage(d, a, level, false)}
	child := &childAttack{hit: hit}
	g.children = append(g.children, child)
	g.gas = &gasSource{
		explosion:     child,
		duration:      d.Mods.Resolve("SkillDuration", nil).Apply(cloud["base_skill_effect_duration"]/1000, modifier.Exact),
		perPoison:     cloud["poisonous_concoction_damage_+%_final_per_active_poison_consumed"] / 100,
		areaPerPoison: cloud["poisonous_concoction_area_of_effect_+%_final_per_active_poison_consumed"] / 100,
		radius:        cloud["active_skill_base_secondary_area_of_effect_radius"] / 10,
		growth:        cloud["active_skill_ground_effect_radius_+%_final_per_second"] / 100,
		cap:           cloud["active_skill_ground_effect_radius_+%_final_per_second_max"] / 100,
	}
}

func (p *poisonSeries) throw(g *damageGroup) {
	if g.gas.unconditional {
		p.spawnGas(g, 1, g.gas.rate, 1)
		return
	}
	ordinary, necrotic := p.stacks()
	hit := min(1, g.damage.ExpectedHits())
	poisoned := min(1, ordinary+necrotic)
	for _, c := range p.clouds {
		poisoned = max(poisoned, c.weight)
	}
	chance := hit * poisoned
	if chance <= 0 {
		return
	}
	n := p.convert(hit) / chance
	a := g.gas
	mult := g.damage.Stats["AcidCloudAttackPct"] / g.damage.Stats["AttackDamagePct"]
	dps := g.damage.CloudPoison() * mult * (1 + n*a.perPoison)
	p.spawnGas(g, chance, dps, 1+n*a.areaPerPoison)
}

func (p *poisonSeries) spawnGas(g *damageGroup, chance, dps, area float64) {
	a := g.gas
	a.spawned += chance
	p.clouds = append(p.clouds, gasCloud{owner: g, contact: p.now + a.contactDelay, end: p.now + a.duration, start: p.now, weight: chance, dps: dps, area: area})
}

func (c gasCloud) advance(to float64) {
	a := c.owner.gas
	if a == nil {
		return
	}
	radius := a.radius * math.Sqrt(c.area) * (1 + min(a.cap, a.growth*(min(c.end, to)-c.start)))
	a.peakArea = max(a.peakArea, radius)
}

func (g *damageGroup) reportGas(s map[string]float64) {
	if g.gas == nil {
		return
	}
	prefix := fmt.Sprintf("Group%dAcid", g.index)
	if g.gas.unconditional {
		prefix = fmt.Sprintf("Group%dGas", g.index)
	}
	s[prefix+"Clouds"] = g.gas.spawned
	s[prefix+"PeakRadius"] = g.gas.peakArea
	s[prefix+"Explosions"] = g.gas.explosion.casts
}

// Перекрывающиеся участки газа дают один эффект. При исчезновении
// сильнейшего облака остаток интервала занимает следующее по урону.
func (p *poisonSeries) advanceClouds(to float64) {
	for t := p.now; t < to; {
		until, best, owner := p.strongestCloud(t, to)
		if owner != nil {
			damage := best * (until - t)
			owner.poisonDamage += damage
			if owner.link != nil {
				owner.link.cloud.damage += damage
			}
		}
		t = until
	}
}

func (p *poisonSeries) strongestCloud(t, to float64) (float64, float64, *damageGroup) {
	until, best := to, 0.
	var owner *damageGroup
	for _, c := range p.clouds {
		if c.end <= t {
			continue
		}
		until = min(until, c.end)
		c.advance(to)
		if t < c.contact {
			until = min(until, c.contact)
			continue
		}
		if dps := c.dps * min(1, c.weight); dps > best {
			best = dps
			owner = c.owner
		}
	}
	return until, best, owner
}
