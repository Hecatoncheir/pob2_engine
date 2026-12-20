package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	soulOffering  = "SoulOfferingPlayer"
	painOffering  = "PainOfferingPlayer"
	boneOffering  = "BoneOfferingPlayer"
	profaneRitual = "ProfaneRitualPlayer"
)

type offeringState struct {
	overlap       int
	available     int
	spikeLife     float64
	windows, pain []offeringWindow
	rituals       []ritualEnd
}

type offeringWindow struct {
	owner                                           *damageGroup
	start, end, next, step, recovery, damage, speed float64
	reserved                                        int
}

type ritualEnd struct {
	saved int
	owner *damageGroup
	at    float64
}

func (t *gemTimeline) setupOfferings(m build.Model) {
	t.offers.overlap = int(configured(m, "offeringOverlaps", 0))
	t.offers.available = int(configured(m, "offeringSkeletons", 0))
	t.offers.spikeLife = configured(m, "offeringSpikeLifetime", math.Inf(1))
}

func (t *gemTimeline) canOffer(g *damageGroup) bool {
	switch g.rite.id {
	case boneOffering:
		return t.shield.available && t.shield.life > 0
	case soulOffering, painOffering:
		return t.offers.available > 0
	case profaneRitual:
		return t.availableCorpses() > 0
	}
	return true
}

func (f *fight) placeOffering(g *damageGroup) {
	a, t := g.rite, &f.gems
	o := &t.offers
	extra := g.bonus("OfferingExtraSkeleton") > 0 && o.available >= 2
	effect := g.bonus("OfferingBuffEffect")
	if extra {
		effect += g.bonus("OfferingExtraEffect")
	}
	duration := min(o.spikeLife, sequenceDuration(g, a.part, a.level))
	w := offeringWindow{owner: g, start: f.now, end: f.now + duration, reserved: 1}
	if extra {
		w.reserved++
	}
	o.available -= w.reserved
	t.add("OfferingSkeletonsUsed", float64(w.reserved))
	w.recovery = g.bonus("OfferingRecovery") / 6000
	w.step = g.bonus("OfferingPowerIntervalMS") / 1000
	w.next = f.now + w.step
	switch a.id {
	case soulOffering:
		w.damage = a.value("power_offering_buff_spell_damage_+%") * (1 + effect/100)
		t.stats["OfferingSpellDamagePct"] = w.damage
	case painOffering:
		w.damage = a.value("pain_offering_damage_+%") * (1 + effect/100)
		w.speed = a.value("pain_offering_attack_and_cast_speed_+%") * (1 + effect/100)
		o.pain = append(o.pain, w)
		t.stats["OfferingMinionDamagePct"] = w.damage
		t.stats["OfferingMinionSpeedPct"] = w.speed
	}
	t.add(a.id+"Seconds", min(f.seconds, w.end)-f.now)
	o.windows = append(o.windows, w)
	g.ready = max(g.ready, w.end)
}

func (o *offeringState) boundary(limit float64) float64 {
	for _, w := range o.windows {
		if w.step > 0 {
			limit = min(limit, w.next)
		}
		limit = min(limit, w.end)
	}
	for _, v := range o.rituals {
		limit = min(limit, v.at)
	}
	return limit
}

func (f *fight) tickOfferings() {
	o := &f.gems.offers
	for i := range o.windows {
		w := &o.windows[i]
		if w.step > 0 && w.next <= f.now+timeEpsilon {
			f.charges.grant(f.now, w.owner, power, 1)
			f.gems.add("OfferingPowerCharges", 1)
			w.next += w.step
		}
		if w.end <= f.now+timeEpsilon {
			o.available += w.reserved
		}
	}
	o.windows = slices.DeleteFunc(o.windows, func(w offeringWindow) bool { return w.end <= f.now+timeEpsilon })
	o.rituals = slices.DeleteFunc(o.rituals, func(v ritualEnd) bool {
		if v.at > f.now+timeEpsilon {
			return false
		}
		f.charges.grant(f.now, v.owner, power, 1)
		f.gems.corpses += v.saved
		f.gems.add("ProfaneCorpsesReturned", float64(v.saved))
		f.gems.add("ProfaneRitualsCompleted", 1)
		return true
	})
}

func (t *gemTimeline) offeringRecovery(f *fight, from, to float64) {
	for _, w := range t.offers.windows {
		amount := max(0, min(w.end, to)-max(w.start, from)) * w.recovery
		if amount <= 0 {
			continue
		}
		life, mana := f.life.current, f.mana.current
		if w.owner.bonus("LockLife") == 0 {
			f.life.restore(t.stats["Life"] * amount)
		}
		f.mana.restore(t.stats["Mana"] * amount)
		t.add("OfferingLifeRecovered", f.life.current-life)
		t.add("OfferingManaRecovered", f.mana.current-mana)
		f.air.crossing(mana, f.mana.current, to)
	}
}

func (o *offeringState) spellFactor(g *damageGroup, now float64) float64 {
	for _, w := range o.windows {
		if w.owner.rite.id != soulOffering || now >= w.end || g.minion || !clientmeta.IsSpell(g.id) {
			continue
		}
		existing := g.damage.Mods.Resolve("Damage", modifier.Scope{"spell": true}).Increased
		return 1 + w.damage/max(1, 100+existing)
	}
	return 1
}

func (f *fight) castRitual(g *damageGroup) {
	o := &f.gems.offers
	duration := sequenceDuration(g, g.rite.part, g.rite.level)
	limit := int(g.rite.value("ritual_of_power_maximum_number_of_rituals"))
	if duration <= 0 || limit <= 0 {
		return
	}
	saved := f.savedCorpses(g, 1)
	f.spendCorpses(1)
	end := f.now + duration
	o.rituals = append(o.rituals, ritualEnd{owner: g, at: end, saved: saved})
	if len(o.rituals) >= limit {
		g.ready = max(g.ready, o.rituals[0].at)
	}
	g.dot.apply(f.now, duration, f.seconds)
	f.gems.add("ProfaneCorpsesReserved", 1)
}

func (g *damageGroup) prepareRitual() {
	if g.rite == nil || g.rite.id != profaneRitual {
		return
	}
	g.damage.DotType = "Chaos"
	base := g.rite.value("base_chaos_damage_to_deal_per_minute") / 60
	g.damage.Stats["DotDPS"] = g.damage.Mods.Resolve("Damage", modifier.Scope{"spell": true, "chaos": true, "dot": true}).Apply(base, modifier.Exact)
}

// Присутствие приношения усредняется только по интервалам жизни приспешника.
func (g *damageGroup) offeringWeight(from, to float64) float64 {
	if g.offering == nil || to <= from {
		return 1
	}
	added := 0.
	for _, w := range g.offering.pain {
		span := max(0, min(w.end, to)-max(from, w.start))
		if span <= 0 {
			continue
		}
		damage := g.damage.Mods.Resolve("MinionDamage", nil).Increased + g.damage.Mods.Resolve("MinionPhysicalDamage", nil).Increased
		speed := g.damage.Mods.Resolve("MinionAttackSpeed", nil).Increased
		factor := (1 + w.damage/max(1, 100+damage)) * (1 + w.speed/max(1, 100+speed))
		added += span * (factor - 1)
	}
	return 1 + added/(to-from)
}

func (p *rotationPlan) prepareOfferingTarget(r *calculation.Result, g *damageGroup) {
	if g.minion {
		g.offering = &p.fight.gems.offers
	}
	if g.rite == nil {
		return
	}
	switch g.rite.id {
	case profaneRitual:
		g.prepareRitual()
		assumption(r, g.id, "Труп резервируется до завершения ритуала. Урон перекрывающихся областей по одной цели не складывается.")
	case soulOffering, painOffering:
		assumption(r, g.id, "Для шипов задан отдельный запас скелетов. После исчезновения шипа скелет доступен снова. Учитываются прямые попадания чар и обычные атаки приспешников.")
	}
}
