package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const extraction = "SoulExtractionPlayer"

type decayPool struct {
	killingHit, threshold float64
	amount                float64
	windows               []*dotWindow
	channel               *damageGroup
}

func (p *rotationPlan) trackDecay() {
	d := &p.fight.gems.decay
	for _, g := range p.groups {
		if g.dot != nil && g.dot.decay > 0 {
			d.windows = append(d.windows, g.dot)
		}
	}
}

func (d *decayPool) advance(t *gemTimeline, from, to float64) {
	if to <= from {
		return
	}
	for _, v := range d.windows {
		d.amount += max(0, min(v.end, to)-from) * v.decay
	}
	g := d.channel
	if g == nil {
		return
	}
	rate := g.rite.value("base_decay_to_consume_per_minute") / 60
	if rate <= 0 {
		return
	}
	spent := min(d.amount, (to-from)*rate)
	d.amount -= spent
	g.damage.Stats["ExtractionBoostSeconds"] += spent / rate
	t.add("DecayConsumed", spent)
}

func (g *damageGroup) prepareExtraction(m build.Model, r *calculation.Result) {
	a := clientmeta.Actions(g.id)[0].Root
	s := g.damage.Stats
	hold := max(g.rite.value("base_minimum_channel_time_ms")/1000, configured(m, "extractionSeconds", 1))
	s["Speed"] = 1 / hold
	s["UsesPerSecond"] = s["Speed"]
	s["ChannelHeldSeconds"] = hold
	s["ChannelManaPerSecond"] = a.Timing(g.rite.level).Cost["ManaPerMinute"] / 60
	s["BaseManaCost"] = s["ChannelManaPerSecond"] * hold
	s["ManaCost"] = math.Floor(s["BaseManaCost"])
	skill := calculation.Result{Stats: s, Modifiers: g.damage.Mods}
	finalSkillCosts(&skill)
	g.damage.DotType = "Chaos"
	mods := g.damage.Mods.Resolve("Damage", modifier.Scope{"chaos": true, "spell": true, "dot": true})
	s["DotDPS"] = mods.Apply(g.rite.value("base_chaos_damage_to_deal_per_minute")/60, modifier.Exact)
	s["ExtractionBoostDPS"] = mods.Apply(g.rite.value("base_chaos_damage_to_deal_per_minute_if_target_has_decay")/60, modifier.Exact)
	assumption(r, g.id, "Стоимость поддержания оплачивается в начале отрезка. Усиление длится до исчерпания распада. Цель остаётся в конусе до прекращения поддержания.")
}

func (f *fight) extractSoul(g *damageGroup) {
	s := g.damage.Stats
	duration := min(s["ChannelHeldSeconds"], f.seconds-f.now)
	if duration <= 0 {
		return
	}
	mana, life := s["ManaCost"], s["LifeCost"]
	ratio := duration / s["ChannelHeldSeconds"]
	s["ManaCost"], s["LifeCost"] = math.Floor(mana*ratio), math.Floor(life*ratio)
	ok := f.beginStrike(g, duration)
	s["ManaCost"], s["LifeCost"] = mana, life
	if !ok {
		return
	}
	start := f.now
	g.uses++
	f.gems.decay.channel = g
	f.until(min(start+duration, f.seconds))
	f.gems.decay.channel = nil
	g.dot.seconds += f.now - start
}

func (g *damageGroup) riteDamage(s map[string]float64) native.Contribution {
	if g.blast != nil {
		return g.boneDamage(s)
	}
	if g.dot == nil {
		return native.Contribution{}
	}
	if g.rite.id == extraction && g.dot.seconds > 0 {
		v := g.damage.Stats
		boosted := v["ExtractionBoostSeconds"]
		s["ExtractionActiveSeconds"] += g.dot.seconds
		s["ExtractionEmpoweredSeconds"] += boosted
		v["DotDPS"] += (v["ExtractionBoostDPS"] - v["DotDPS"]) * boosted / g.dot.seconds
	}
	return native.Contribution{Dot: g.dotDPS(s)}
}

func fieldSkill(r *calculation.Result, skill build.Gem, source string) bool {
	chains := clientmeta.Actions(skill.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return false
	}
	a := chains[0].Root
	switch a.ID {
	case "TriggeredSandDiskBloodGroundPlayer", "RadiancePlayer", "FlamewalkerPlayer":
		r.Stats["FieldLevel"] = float64(skill.Level)
		assumption(r, source, "Площадь действует без отдельного удара по цели. Перекрывающиеся участки одного типа не складываются.")
		return true
	}
	return false
}

func (p *rotationPlan) addField(m build.Model, r *calculation.Result, g *damageGroup) {
	c := clientmeta.Actions(g.id)[0].Root
	if c.Has("HasReservation") && !spiritAvailable(r, g.index) {
		return
	}
	g.automatic = true
	level := int(g.damage.Stats["FieldLevel"])
	a := gemRite{id: c.ID, level: level, part: c.Parts[0]}
	seconds := p.fight.seconds
	if c.ID == "TriggeredSandDiskBloodGroundPlayer" {
		g.diskGround(m, r, a, seconds)
	} else {
		g.burningField(m, r, a, seconds)
	}
	p.groups = append(p.groups, g)
}

func (g *damageGroup) diskGround(m build.Model, r *calculation.Result, a gemRite, seconds float64) {
	v := &dotWindow{}
	duration := sequenceDuration(g, a.part, a.level)
	if rate := configured(m, "expiredDiskRate", 0); rate > 0 {
		for i := 1; float64(i)/rate < seconds; i++ {
			v.apply(float64(i)/rate, duration, seconds)
		}
	}
	g.dot = v
	g.damage.DotType = "Physical"
	base := a.value("base_physical_damage_to_deal_per_minute") / 60
	g.damage.Stats["DotDPS"] = g.damage.Mods.Resolve("Damage", modifier.Scope{"dot": true, "physical": true, "area": true}).Apply(base, modifier.Exact)
	r.Stats["DiskBloodGroundSeconds"] = v.seconds
	assumption(r, g.id, "Задана частота истечения дисков в зоне цели. Первый диск исчезает через один интервал.")
}

func (g *damageGroup) burningField(m build.Model, r *calculation.Result, a gemRite, seconds float64) {
	base := (a.value("secondary_minimum_base_fire_damage") + a.value("secondary_maximum_base_fire_damage")) / 2
	scope := modifier.Scope{"area": true, "fire": true, "elemental": true}
	base = g.damage.Mods.Resolve("Damage", scope).Apply(base, modifier.Exact)
	contact := min(seconds, configured(m, "burningFieldSeconds", seconds))
	if a.id == "FlamewalkerPlayer" {
		r.Stats["FlamewalkerSpreadRadius"] = a.value("flamewalker_ignite_proliferation_radius") * areaScale(g.damage.Mods, 0, 0)
		r.Stats["FlamewalkerSpreadDelay"] = a.value("active_skill_ignite_proliferation_delay_ms") / 1000
	} else {
		area := g.damage.Mods.Resolve("Area", nil).Increased + g.damage.Mods.Resolve("LightRadius", nil).Increased
		r.Stats["RadianceRadius"] = a.value("active_skill_base_area_of_effect_radius") * math.Sqrt(max(0, 1+area/100))
	}
	if !g.damage.Mods.Resolve("CannotIgnite", nil).Known {
		g.oilDamage = contact * g.damage.GroundIgniteDPS(base)
	}
	r.Stats[a.id+"IgniteSeconds"] = contact
	assumption(r, g.id, "По умолчанию цель находится в зоне огня весь бой. Распространение на соседей не добавляет повторный поджог основной цели.")
}
