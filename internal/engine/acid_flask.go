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

type acidFlask struct {
	explosion                                               *childAttack
	duration, perPoison, areaPerPoison, radius, growth, cap float64
	spawned, peakArea                                       float64
}
type acidCloud struct {
	owner                         *damageGroup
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

func (f *fight) preparePoison(m build.Model, groups []*damageGroup) {
	for _, g := range groups {
		level := int(g.damage.Stats["AcidLevel"])
		if level == 0 {
			continue
		}
		g.prepareAcid(level)
		f.poison = &poisonSeries{}
	}
	if f.poison == nil {
		return
	}
	initial := configured(m, "targetPoisonStacks", 0)
	if m.Config["enemyPoisoned"].Value == "true" {
		initial = max(1, initial)
	}
	duration := clientmeta.Ailments().PoisonSeconds
	f.poison.add(nil, native.PoisonHit{Seconds: duration, Limit: initial}, initial)
}

func (g *damageGroup) prepareAcid(level int) {
	parts := clientmeta.Actions(g.id)[0].Root.Parts
	d := g.damage
	d.Stats = maps.Clone(d.Stats)
	d.Stats["WeaponPhysicalMin"] = parts[0].Value(level, "main_hand_weapon_minimum_physical_damage")
	d.Stats["WeaponPhysicalMax"] = parts[0].Value(level, "main_hand_weapon_maximum_physical_damage")
	cloud := parts[1].Stats
	part := parts[2]
	a := clientmeta.Action{ID: part.ID, Kind: "attack", Parts: []clientmeta.Part{part}, Tags: []string{"Attack", "Area", "Hit"}}
	hit := &damageGroup{index: g.index, id: part.ID, automatic: true, grantedAttack: true, life: g.life, mana: g.mana, damage: childDamage(d, a, level, false)}
	child := &childAttack{hit: hit}
	g.children = append(g.children, child)
	g.acid = &acidFlask{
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
	a := g.acid
	mult := g.damage.Stats["AcidCloudAttackPct"] / g.damage.Stats["AttackDamagePct"]
	dps := g.damage.CloudPoison() * mult * (1 + n*a.perPoison)
	a.spawned += chance
	g.timedPoison = true
	p.clouds = append(p.clouds, acidCloud{g, p.now + a.duration, p.now, chance, dps, 1 + n*a.areaPerPoison})
}

func (c acidCloud) advance(from, to float64) {
	dt := max(0, min(c.end, to)-max(from, c.start))
	if dt <= 0 {
		return
	}
	a := c.owner.acid
	radius := a.radius * math.Sqrt(c.area) * (1 + min(a.cap, a.growth*(min(c.end, to)-c.start)))
	a.peakArea = max(a.peakArea, radius)
}

func (f *fight) detonateAcid() {
	p := f.poison
	if p == nil {
		return
	}
	p.advance(f.now)
	pending := p.clouds
	p.clouds = nil
	for _, c := range pending {
		explosion := c.owner.acid.explosion
		explosion.casts += c.weight
		f.extraStrike(explosion.hit, c.weight)
	}
}

func (g *damageGroup) reportAcid(s map[string]float64) {
	if g.acid == nil {
		return
	}
	prefix := fmt.Sprintf("Group%dAcid", g.index)
	s[prefix+"Clouds"] = g.acid.spawned
	s[prefix+"PeakRadius"] = g.acid.peakArea
	s[prefix+"Explosions"] = g.acid.explosion.casts
}

// Перекрывающиеся участки газа дают один эффект. При исчезновении
// сильнейшего облака остаток интервала занимает следующее по урону.
func (p *poisonSeries) advanceClouds(to float64) {
	for t := p.now; t < to; {
		until, best, owner := p.strongestCloud(t, to)
		if owner != nil {
			owner.poisonDamage += best * (until - t)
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
		c.advance(t, to)
		if dps := c.dps * c.weight; dps > best {
			best = dps
			owner = c.owner
		}
	}
	return until, best, owner
}
