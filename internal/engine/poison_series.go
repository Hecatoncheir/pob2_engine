package engine

import (
	"cmp"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Обычный яд занимает место до истечения или превращения. Некротический
// получает полный срок исходного яда и больше не занимает это место.
type poisonDose struct {
	owner                     *damageGroup
	end, duration, count, dps float64
	necrotic                  bool
}

type poisonSeries struct {
	throughGas           bool
	coatedHits           float64
	doses                []poisonDose
	now, converted, peak float64
	clouds               []gasCloud
}

func (p *poisonSeries) advance(now float64) {
	for _, d := range p.doses {
		if d.owner != nil {
			d.owner.poisonDamage += d.dps * d.count * max(0, min(now, d.end)-p.now)
		}
	}
	p.advanceClouds(now)
	p.now = now
	p.doses = slices.DeleteFunc(p.doses, func(d poisonDose) bool { return d.end <= now+timeEpsilon })
	p.clouds = slices.DeleteFunc(p.clouds, func(c gasCloud) bool { return c.end <= now+timeEpsilon })
}

func (p *poisonSeries) stacks() (regular, necrotic float64) {
	for _, d := range p.doses {
		if d.necrotic {
			necrotic += d.count
		} else {
			regular += d.count
		}
	}
	return
}

func (p *poisonSeries) add(g *damageGroup, v native.PoisonHit, count float64) {
	if count <= 0 || v.Seconds <= 0 || v.Limit <= 0 {
		return
	}
	regular, _ := p.stacks()
	if v.Locked && regular > 0 {
		return
	}
	p.doses = append(p.doses, poisonDose{owner: g, end: p.now + v.Seconds, duration: v.Seconds, dps: v.DPS, count: count})
	if regular+count > v.Limit {
		p.cap(v.Limit)
	}
}

// При одинаковом уроне оставляем более долгий яд. Ограничение относится
// ко всей цели, поэтому удары двух групп не удваивают число ядов.
func (p *poisonSeries) cap(limit float64) {
	slices.SortStableFunc(p.doses, func(a, b poisonDose) int {
		return cmp.Or(cmp.Compare(b.dps, a.dps), cmp.Compare(b.end, a.end))
	})
	for i, d := range p.doses {
		if d.necrotic {
			continue
		}
		p.doses[i].count = min(d.count, limit)
		limit -= p.doses[i].count
	}
	p.doses = slices.DeleteFunc(p.doses, func(d poisonDose) bool { return d.count <= timeEpsilon })
}

func (p *poisonSeries) convert(chance float64) float64 {
	converted := 0.
	for i, d := range p.doses {
		if d.necrotic {
			continue
		}
		d.count *= chance
		p.doses[i].count -= d.count
		d.necrotic = true
		d.end = p.now + d.duration
		converted += d.count
		p.doses = append(p.doses, d)
	}
	p.doses = slices.DeleteFunc(p.doses, func(d poisonDose) bool { return d.count <= timeEpsilon })
	p.converted += converted
	_, n := p.stacks()
	p.peak = max(p.peak, n)
	return converted
}

func (f *fight) poisonHit(g *damageGroup) {
	p := f.poison
	if p == nil || g.link != nil {
		return
	}
	p.advance(f.now)
	// Сам снаряд, создавший облако, не мог пролететь через него.
	hit := p.projectilePoison(g)
	if g.gas != nil {
		p.throw(g)
		f.startVipers(g)
	}
	if g.burst != nil {
		p.add(g, *g.burst, min(1, g.damage.ExpectedHits()))
	}

	if hit.Chance > 0 {
		g.timedPoison = true
		p.add(g, hit, hit.Chance*max(1, g.damage.Target.HitsPerUse))
	}
}

// Несколько перекрывающихся облаков не умножают бонус. Для
// вероятностного облака нельзя гарантировать отравление на каждом ударе.
func (p *poisonSeries) projectilePoison(g *damageGroup) native.PoisonHit {
	d := g.damage
	if !p.throughGas || !clientmeta.HasTag(g.id, "Projectile") {
		return d.PoisonHit()
	}
	bonus := 0.
	for _, cloud := range p.clouds {
		if cloud.owner == nil || cloud.weight < 1 || p.now < cloud.contact || p.now < cloud.start || p.now >= cloud.end {
			continue
		}
		s := cloud.owner.damage.Stats
		if s["ToxicResidue"] > 0 {
			bonus = max(bonus, s["ToxicResiduePoisonMorePct"])
		}
	}
	if bonus == 0 {
		return d.PoisonHit()
	}
	d.Mods = slices.Clone(d.Mods)
	d.Mods.Add("PoisonChance", modifier.Base, 100, "support.toxicResidue")
	d.Mods.Add("PoisonMagnitude", modifier.More, bonus, "support.toxicResidue")
	hit := d.PoisonHit()
	p.coatedHits += hit.Chance * max(1, d.Target.HitsPerUse)
	return hit
}

func (f *fight) finishPoison(stats map[string]float64) {
	if f.poison == nil {
		return
	}
	f.poison.advance(f.seconds)
	if f.poison.coatedHits > 0 {
		stats["ToxicResiduePoisonHits"] = f.poison.coatedHits
	}
	stats["PoisonsConverted"] = f.poison.converted
	stats["PeakNecroticPoisons"] = f.poison.peak
}

func (g *damageGroup) meanPoison(seconds float64) float64 {
	if seconds <= 0 {
		return 0
	}
	return g.poisonDamage / seconds
}
