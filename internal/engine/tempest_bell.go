package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Удары по колоколу и по цели различаются. Состояния врага сами
// по себе не дают стихийный урон колоколу.
type tempestBell struct {
	wave *childAttack
	comboMeter
	limit, hits, interval, bonus float64
	duration, until, next        float64
	waves, detonated             float64
}

func bellStats(r *calculation.Result, g build.Gem) {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	s := r.Stats
	s["BellLevel"] = float64(g.Level)
	s["BellCombo"] = p.Value(g.Level, "active_skill_required_number_of_combo_stacks")
	s["BellHitLimit"] = p.Value(g.Level, "bell_hit_limit")
	s["BellMorePerHit"] = a.QualityBonus(g.Quality, "tempest_bell_damage_+%_final_per_time_hit")
	s["BaseDuration"] = p.Stats["base_skill_effect_duration"] / 1000
}

func (p *rotationPlan) prepareBells(m build.Model, r *calculation.Result) {
	for _, g := range p.manual {
		if g.damage.Stats["BellLevel"] > 0 {
			b := g.prepareBell(m, r)
			p.fight.bells = append(p.fight.bells, b)
		}
	}
	if len(p.fight.bells) == 0 {
		return
	}
	p.fight.independent = true
	canStrike := false
	for _, g := range p.manual {
		g.attachBlast()
		canStrike = canStrike || bellStrike(g)
	}
	if !canStrike && !p.fight.bells[0].ready(0) {
		missing(r, "baseCombo", "Для установки колокола укажите начальное комбо или включите в ротацию удар посохом.")
	}
	assumption(r, "rotation.bell", "Удары посохом набирают комбо. После установки колокол и цель находятся в зоне следующих атак. Время между волнами и прочность взяты из клиента. Состояния на колоколе задаются отдельно.")
}

func (g *damageGroup) attachBlast() {
	if g.timing == nil || !g.timing.perfect {
		return
	}
	a := clientmeta.Actions(g.id)[0].Root
	if a.ID == "GatheringStormPlayer" {
		g.timing.bell = g.timedChild(a.Parts[3], int(g.damage.Stats["ChannelLevel"]))
	}
}

func bellStrike(g *damageGroup) bool {
	return clientmeta.HasTag(g.id, "Strike") && staffAttack(g.id)
}

func (g *damageGroup) prepareBell(m build.Model, r *calculation.Result) *tempestBell {
	s := g.damage.Stats
	level := int(s["BellLevel"])
	wave := clientmeta.Actions(g.id)[0].Root.Parts[2]
	var mods modifier.List
	for _, element := range []string{"Fire", "Cold", "Lightning"} {
		amount := math.Floor(configured(m, "bell"+element+"Ailments", 0)) * wave.Value(level, "tempest_bell_physical_damage_%_as_elemental_per_ailment")
		if amount > 0 {
			mods.Add("PhysicalAsExtra"+element, modifier.Base, amount, "rotation.bell")
		}
	}
	radius := wave.Stats["active_skill_base_area_of_effect_radius"] / 10
	area := wave.Stats["tempest_bell_area_of_effect_+%_final_per_1_unit_of_knockback"] * configured(m, "knockbackMetres", 0) * 10
	r.Stats["BellWaveRadiusMetres"] = radius * math.Sqrt(1+max(0, area)/100)
	g.bell = &tempestBell{
		wave:     g.childPart(wave, level, mods),
		interval: wave.Stats["bell_shockwave_cooldown_ms"] / 1000, limit: s["BellHitLimit"], bonus: s["BellMorePerHit"],
		duration: s["Duration"], comboMeter: newCombo(m, g, s["BellCombo"]),
	}
	return g.bell
}

func (b *tempestBell) ready(now float64) bool {
	return b == nil || now+timeEpsilon >= b.until && b.available(now)
}

func (b *tempestBell) place(now float64) {
	b.hits = 0
	b.until = now + b.duration
	b.next = now
}

func (f *fight) bellContact(g *damageGroup) {
	if g.bell != nil {
		g.bell.place(f.now)
		return
	}
	if len(f.bells) == 0 || g.minion || g.automatic {
		return
	}
	for _, b := range f.bells {
		if bellStrike(g) {
			b.gain(f.now, g.damage.ExpectedHits()*(1+g.bonus("ExtraCombo")/100))
		}
		if f.now < b.until && g.damage.ExpectedHits() > 0 {
			b.contact(f, g)
		}
	}
}

func staffAttack(id string) bool {
	for _, a := range clientmeta.Attacks(id) {
		if a.Weapon == "staff" {
			return true
		}
	}
	return false
}

func (b *tempestBell) contact(f *fight, g *damageGroup) {
	if g.timing != nil && g.timing.bell != nil {
		b.detonated++
		b.until = f.now
		child := g.timing.bell
		child.casts++
		f.extraStrike(child.hit, 1)
		part := clientmeta.Actions(g.id)[0].Root.Parts[3]
		f.gains.shocked.start(f.now, f.seconds, part.Stats["base_skill_effect_duration"], 1)
		return
	}
	if f.now+timeEpsilon < b.next {
		return
	}
	b.next = f.now + b.interval
	b.wave.casts++
	b.waves++
	b.hits++
	f.extraStrike(b.wave.hit, 1+b.bonus*b.hits/100)
	if b.hits >= b.limit {
		b.until = f.now
	}
}

func (b *tempestBell) report(s map[string]float64, prefix string, seconds float64) {
	if b == nil {
		return
	}
	b.expire(seconds)
	s[prefix+"BellComboRequired"] = b.need
	s[prefix+"BellComboTimeout"] = b.timeout
	s[prefix+"BellComboExpired"] = b.lost
	s[prefix+"BellAdditionalUses"] = b.reused
	s[prefix+"BellWaves"] = b.waves
	s[prefix+"BellComboSpent"] = b.spent
	s[prefix+"BellComboLeft"] = b.combo
	s[prefix+"BellsDetonated"] = b.detonated
}

func (b *tempestBell) nextUse(now, ready, end float64) float64 {
	if !b.available(now) {
		return end
	}
	return max(now, ready, b.until)
}
