package engine

import "github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"

func (v *darknessState) observeShades(a *actionSeries) {
	if a == nil {
		return
	}
	switch a.kind {
	case "nightmare":
		v.nightmare = a
		v.enabled = true
	case "prey", "counter":
		v.enabled = true
	}
}

func (v *darknessState) breakStealth(id string) bool {
	if clientmeta.HasTag(id, "Attack") {
		return true
	}
	if !clientmeta.HasTag(id, "DoesNotBreakStealth") {
		v.stealth = false
	}
	return false
}

func (a *actionSeries) stalk(f *fight) {
	f.gems.night.stealth = true
	f.shadeCreated()
	v := &f.gems.night
	if v.nightmare != nil {
		v.illusions = append(v.illusions, f.now+6)
	}
	f.gems.add("PreyMarks", 1)
	a.owner.ready = max(a.expires, a.owner.ready)
	if a.delay > 0 && a.delay <= a.duration {
		a.next = f.now + a.delay
		a.owner.ready = a.next
	}
}
func (a *actionSeries) hunt(f *fight) {
	a.next = 0
	a.expires = f.now
	a.owner.ready = f.now
	before := f.life.current
	f.life.restore(f.life.cap * a.root("bloodstalker_%_maximum_life_recovered_on_marked_kill") / 100)
	f.gems.add("PreyLifeRestored", f.life.current-before)
	f.gems.add("PreyKilled", 1)
	if a.reaction.nearby < 1 || len(a.hits) == 0 {
		return
	}
	f.gems.add("DeathtouchedHits", a.reaction.nearby)
	a.reaction.events++
	part := len(a.hits) - 1
	factor := 1.
	if a.owner.damage.Stats["OffHandSpeed"] > 0 {
		factor *= 1 + a.child("active_skill_damage_+%_final_while_dual_wielding")/100
	}
	a.attack(f, part, f.now, factor)
}
func (a *actionSeries) ancestralSpell(g *damageGroup) bool {
	if !a.reaction.boosted && !g.support.ancestral || a.last == g && a.lastUse == g.uses {
		return false
	}
	chance := a.root("skill_grants_%_chance_to_summon_ancestral_raging_spirit_on_hit_with_ancestrally_boosted_fire_spell") / 100
	if a.credit.take(min(1, chance*g.damage.ExpectedHits())) == 0 {
		return false
	}
	a.last, a.lastUse = g, g.uses
	return true
}

// Пепел усиливает воспламеняемость, а не урон огнём (KeywordPopups).
func (f *fight) flammabilityFactor(g *damageGroup) float64 {
	factor := 1.
	if f.oil.covered(f.now) {
		factor += 2
	}
	if f.now < f.gains.ash.end {
		factor += f.gains.ash.value / 100
	}
	if g.damage.Stats["AshOnHit"] >= 100 && g.damage.ExpectedHits() > 0 {
		f.gains.ash.start(f.now, f.seconds, 4000, 100)
	}
	return factor
}
