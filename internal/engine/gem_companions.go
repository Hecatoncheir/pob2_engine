package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Запас трупов общий для всех применений. Поддержание горения рядом
// с движущимся ядром не следует приравнивать к попаданию взрыва.
func addVolatileCore(m build.Model, r *calculation.Result, gem build.Gem, source string) string {
	c := clientmeta.Actions(gem.ID)
	if len(c) != 1 || c[0].Root.ID != "VolatileDeadPlayer" || len(c[0].Root.Parts) < 3 {
		return ""
	}
	a := c[0].Root
	p := a.Parts[1]
	lo := p.Value(gem.Level, "spell_minimum_base_fire_damage")
	hi := p.Value(gem.Level, "spell_maximum_base_fire_damage")
	if lo <= 0 || hi < lo {
		return ""
	}
	r.Stats["CoreSeconds"] = a.Parts[0].Value(gem.Level, "base_skill_effect_duration") / 1000
	r.Stats["CoreCorpses"] = a.Parts[0].Value(gem.Level, "volatile_dead_base_number_of_corpses_to_consume")
	r.Modifiers.Add("Seconds", modifier.Base, a.Timing(gem.Level).Cast, source)
	addCastTime(r, gem.ID, source)
	addCritical(r, a.Parts[0].Critical[gem.Level]/100, source)
	if configured(m, "nearbyCorpses", 0) == 0 {
		missing(r, "nearbyCorpses", "Для создания ядер укажите начальный запас доступных трупов.")
	}
	aura := a.Parts[2]
	r.Stats["CoreAuraBase"] = (aura.Value(gem.Level, "spell_minimum_base_fire_damage") + aura.Value(gem.Level, "spell_maximum_base_fire_damage")) / 2
	r.Stats["CoreAuraRadiusMetres"] = aura.Value(gem.Level, "active_skill_base_area_of_effect_radius") / 10
	r.Stats["CoreApproachSeconds"] = configured(m, "coreApproachSeconds", 0)
	assumption(r, source+".aura", "Ядро один раз поджигает цель при сближении до взрыва. По умолчанию цель уже в области. Урон перекрывающихся поджогов определяется сильнейшим эффектом.")
	return addGemDamage(r, []any{"fire", lo, hi}, source)
}

func (f *fight) castCore(g *damageGroup) {
	s := g.damage.Stats
	n := int(s["CoreCorpses"])
	if n <= 0 || f.gems.availableCorpses() < n {
		g.ready = f.corpseReady()
		return
	}
	cast := f.castTime(g)
	if !f.beginStrike(g, cast) {
		return
	}
	end := f.now + cast
	f.until(min(end, f.seconds))
	if f.dead || end > f.seconds+timeEpsilon {
		return
	}
	f.createCore(g)
}

func (f *fight) createCore(g *damageGroup) {
	s := g.damage.Stats
	n := int(s["CoreCorpses"])
	if n <= 0 || f.gems.availableCorpses() < n {
		return
	}
	g.uses++
	f.spendCorpses(n - f.savedCorpses(g, n))
	f.gems.add("VolatileCores", 1)
	f.approachCore(g)
	f.queueAttack(scheduledAttack{at: f.now + s["CoreSeconds"], hit: g, factor: 1, core: true})
}

type sniperMark struct {
	hand                  bool
	remaining             float64
	until, bonus, charges float64
	crit                  remainder
}

func (f *fight) sniperFactor(g *damageGroup) float64 {
	p := &f.gems.mark
	if p.until <= f.now+timeEpsilon {
		return 1
	}
	crit := g.damage.Stats["CritChance"] / 100
	if p.hand {
		return f.handMarkFactor(p, g, crit)
	}
	if p.crit.take(crit*g.damage.ExpectedHits()) < 1 {
		return 1
	}
	p.until = 0
	f.charges.grant(f.now, g, frenzy, p.charges)
	f.gems.add("SniperMarkActivations", 1)
	return 1 + p.bonus/(100+crit*g.damage.Stats["CritBonus"])/max(1, g.damage.Target.HitsPerUse)
}

// Метка расходуется первым критическим попаданием. Урон усредняем
// сразу, а целые заряды выдаём по накопленной вероятности активации.
func (p *sniperMark) consume(crit, hits float64) float64 {
	if hits <= 0 || crit <= 0 || p.remaining <= 0 {
		return 0
	}
	attempts := math.Ceil(hits)
	prob := 1 - math.Pow(1-min(1, crit*hits/attempts), attempts)
	used := p.remaining * prob
	p.remaining -= used
	return used
}

func (f *fight) handMarkFactor(p *sniperMark, g *damageGroup, crit float64) float64 {
	hits := g.damage.ExpectedHits()
	used := p.consume(crit, hits)
	if used <= 0 {
		return 1
	}
	f.gems.add("SniperMarkExpectedActivations", used)
	if p.crit.take(used) > 0 {
		f.charges.grant(f.now, g, frenzy, p.charges)
		f.gems.add("SniperMarkActivations", 1)
	}
	return 1 + used*p.bonus/(100+crit*g.damage.Stats["CritBonus"])/hits
}

type boneShield struct {
	available                                  bool
	owner                                      *damageGroup
	distance                                   float64
	rite                                       *gemRite
	life, damage, interval, next, until, after float64
	broken                                     bool
}

func (b *boneShield) setup(m build.Model) {
	b.distance = configured(m, "enemyDistance", 0)
	b.life = configured(m, "offeringMinionLife", 0)
	b.damage = configured(m, "offeringHitDamage", 0)
	b.interval = configured(m, "offeringHitInterval", 0)
}

func (b *boneShield) place(a *gemRite, now float64) {
	b.rite = a
	b.broken = false
	b.until = now + a.value("base_skill_effect_duration")/1000
	if b.next == 0 {
		b.next = now + b.interval
	}
}

func (b *boneShield) receive(now, hit float64) (float64, bool) {
	if b.rite == nil || now+timeEpsilon >= b.until {
		return hit, false
	}
	v := b.rite.value
	if b.broken {
		if now+timeEpsilon >= b.after {
			return hit, false
		}
		return hit * (1 + v("bone_offering_damage_taken_+%_final_after_shield_loss")/100), false
	}
	if 100*hit > b.life*v("bone_offering_hit_threshold_%_of_maximum_life") {
		b.broken = true
		b.after = now + (v(boneAfterTime)+b.rite.afterShieldMS)/1000
		return 0, true
	}
	return hit * (1 + v("bone_offering_damage_taken_+%_final")/100), false
}

func (t *gemTimeline) offeringHits(now float64) {
	b := &t.shield
	if b.rite == nil || b.interval <= 0 {
		return
	}
	for b.next <= now+timeEpsilon {
		damage, broken := b.receive(b.next, b.damage)
		t.add("OfferingMinionDamageTaken", damage)
		t.add("OfferingPreventedDamage", b.damage-damage)
		if broken {
			t.add("OfferingShieldsBroken", 1)
			b.explode(t)
		}
		b.next += b.interval
	}
}
