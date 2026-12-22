package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const readiedGain = "non_skill_base_all_damage_%_to_gain_as_physical_if_used_from_readied"

type perforate struct {
	boosted                                                                             bool
	step                                                                                int
	diskPeriod, diskContact, diskHits                                                   float64
	repeat, free, readied, blood, sand                                                  bool
	middle, final, normal, drill, interval, contact, more, chance, quality, slash, disk float64
	stabs, finishers, repeats, contacts, extras                                         float64
	bleed                                                                               native.BleedSeries
}

func bloodAreaSupport(local *modifier.List, p clientmeta.Part, source string) bool {
	if v := p.Stats["support_buffed_heralds_buff_effect_+%_final"]; v > 0 && len(p.Stats) == 1 {
		local.Add("HeraldBuff", modifier.More, v, source)
		return true
	}
	return pureSkillAreaSupport(local, p, source)
}

func pureSkillAreaSupport(local *modifier.List, p clientmeta.Part, source string) bool {
	const key = "base_skill_area_of_effect_+%"
	value, ok := p.Stats[key]
	if !ok || len(p.Stats) != 1 || len(p.Flags)+len(p.Values)+len(p.Base) != 0 {
		return false
	}
	local.Add("SkillArea", modifier.Increase, value, source)
	return true
}

func applyBloodHerald(m build.Model, g build.Gem, r *calculation.Result, a clientmeta.Action, local modifier.List) {
	parts := a.Parts
	bloodExplosionArea(g, r, parts[1], local, "HeraldBlood")
	pct := parts[0].Values[g.Level]["herald_of_blood_bleeding_effect_granted_+%"]
	pct = local.Resolve("HeraldBuff", nil).Apply(pct, modifier.Floor)
	r.Modifiers.Add("BleedMagnitude", modifier.Increase, pct, "herald.blood")
	r.Stats["HeraldBloodMagnitude"] = pct
	r.Stats["HeraldBloodExplosionPct"] = parts[1].Value(g.Level, bloodExplosionPct) + a.QualityBonus(g.Quality, bloodExplosionPct)
	low := parts[1].Value(g.Level, "main_hand_weapon_minimum_physical_damage")
	high := parts[1].Value(g.Level, "main_hand_weapon_maximum_physical_damage")
	mods := append(utilityModifiers(r), local...)
	r.Stats["HeraldBloodBaseAverage"] = heraldHitDamage(m, r, mods, "HeraldBlood", "physical", (low+high)/2)
}

func (g *damageGroup) preparePerforate(m build.Model, r *calculation.Result, parts []clientmeta.Part, gem build.Gem) {
	byID := map[string]clientmeta.Part{}
	for _, p := range parts {
		byID[p.ID] = p
	}
	drill := byID["PerforateFinalStrikeDrillPlayer"]
	disk := byID["PerforateFinalStrikeMiniSandPlayer"]
	duration := disk.Stats["base_skill_effect_duration"] / 1000
	const speed = "supplementary_stat_container_attack_speed_+%_final"
	base := parts[0].Damage[gem.Level]
	s := g.damage.Stats
	p := &perforate{
		diskPeriod:  disk.Stats["sand_disk_hit_frequency_ms"] / 1000,
		diskContact: min(duration, configured(m, "sandDiskContactSeconds", 0)),
		repeat:      s["RepeatFinalStrike"] > 0,
		readied:     m.Config["perforateReadied"].Value == "true" || m.Config["usedReadied"].Value == "true",
		blood:       m.Config["onBloodStance"].Value == "true",
		sand:        m.Config["onSandStance"].Value == "true",
		normal:      1 + s["NonFinalSpeedPct"]/max(1, 100+g.damage.Mods.Resolve("Speed", native.HitScope("melee", "physical")).Increased),
		middle:      1 + byID["PerforateMiddleStrikesPlayer"].Stats[speed]/100,
		final:       1 + byID["PerforateFinalStrikePlayer"].Stats[speed]/100,
		drill:       drill.Damage[gem.Level] / base,
		slash:       byID["PerforateFinalStrikeBloodSlashPlayer"].Damage[gem.Level] / base,
		disk:        byID["PerforateFinalStrikeMiniSandPlayer"].Damage[gem.Level] / base,
		interval:    drill.Stats["perforate_drill_hit_frequency_ms"] / 1000,
		contact:     configured(m, "drillContactSeconds", 0),
		more:        drill.Stats["active_skill_bleeding_effect_+%_final"],
		chance:      drill.Stats["base_chance_to_inflict_bleeding_%"],
		quality:     clientmeta.Actions(g.id)[0].Root.QualityBonus(gem.Quality, readiedGain),
	}
	if p.drill <= 0 || p.interval <= 0 || p.final <= 0 || p.middle <= 0 {
		warn(r, "rotation.perforate", "В данных клиента нет параметров завершающего удара.")
		return
	}
	if p.readied {
		p.step = 3
	}
	g.drill = p
	assumption(r, "rotation.perforate", "Перфорация рассчитана для одной цели. Три укола и завершающее бурение. После первого контакта дополнительные попадания зависят от времени контакта с целью. По умолчанию учитывается один контакт.")
}

func (p *perforate) period(g *damageGroup) float64 {
	speed := g.damage.Stats["Speed"]
	switch p.step {
	case 0:
		return 1 / (speed * p.normal)
	case 1, 2:
		return 1 / (speed * p.normal * p.middle)
	default:
		return 1 / (speed * p.final)
	}
}

func (f *fight) perforateStep(g *damageGroup) {
	p := g.drill
	period := f.passivePeriod(g, p.period(g))
	if !p.free && (!f.waitMana(g) || !f.startAction(g)) {
		f.until(min(f.seconds, f.now+period))
		return
	}
	end := f.now + period/(1+g.support.faster/100)
	f.until(min(f.seconds, end))
	if f.dead || end > f.seconds+1e-9 {
		g.unfinished++
		return
	}
	if !p.free {
		g.uses++
	} else {
		p.repeats++
	}
	factor := 1.
	if g.rageFactor > 0 {
		factor = g.rageFactor
	}
	f.perforateHit(g, factor*(1+g.magic.dark))
}

// Дух предков повторяет именно выполненную часть серии. Бурение
// повторяется с собственным интервалом, без новой платы за применение.
func (f *fight) perforateStab(g *damageGroup, factor float64, boosted bool) {
	p := g.drill
	p.stabs++
	p.step++
	f.strikeOnce(g, factor)
	if boosted {
		for range 2 {
			f.extraStrike(g, factor*echoFactor)
		}
	}
}

func (f *fight) perforateHit(g *damageGroup, factor float64) {
	p := g.drill
	final := p.step == 3
	boosted := f.drillBoost(g, final)
	if !final {
		f.perforateStab(g, factor, boosted)
		return
	}
	p.finishers++
	if p.readied {
		factor *= 1 + p.quality/100
	}
	f.drillSeries(g, factor)
	if boosted {
		for range 2 {
			f.drillSeries(g, factor*echoFactor)
		}
	}
	f.coatedStrike(g, factor, boosted)
	p.free = p.repeat && !p.free
	if !p.free {
		p.step = 0
		p.readied = false
	}
}

func (f *fight) drillBoost(g *damageGroup, final bool) bool {
	// Повтор — часть уже оплаченного удара. Он сохраняет усиление,
	// но не использует новое окно и не перезапускает его таймер.
	if g.drill.free {
		return g.drill.boosted
	}
	if f.passive.stats == nil {
		return false
	}
	boost := g.periodicBoost(f.now) || f.passive.window > f.now || final && g.damage.Stats["AncestralFinal"] > 0
	f.passive.window = 0
	g.drill.boosted = boost
	if boost {
		f.passive.stats["AncestralBoosts"]++
	}
	return boost
}

func (f *fight) drillSeries(g *damageGroup, factor float64) {
	p := g.drill
	f.drillContact(g, factor*p.drill)
	for i := 1; float64(i)*p.interval < p.contact-timeEpsilon; i++ {
		at := f.now + float64(i)*p.interval
		if at > f.seconds+timeEpsilon {
			break
		}
		f.pulses = append(f.pulses, pulseStream{group: g, at: at, count: 1, drill: true, factor: factor * p.drill})
	}
}

func (f *fight) perforateBleed(g *damageGroup, factor, chance, more float64) {
	d := g.damage.Scaled(factor)
	w := &f.passive.effects
	if w.bloodSpeed > 0 && f.now >= w.bloodEnd {
		d.Mods = append(modifier.List(nil), d.Mods...)
		d.Mods.Add("BleedFaster", modifier.Increase, -w.bloodSpeed, "rotation.stance")
	}
	g.drill.bleed.Add(d, f.now, chance, more)
}

func (f *fight) drillContact(g *damageGroup, factor float64) {
	p := g.drill
	p.contacts++
	g.armour.final = true
	f.resolveStrike(g, factor, p.chance, p.more)
	g.armour.final = false
}

func (f *fight) coatedStrike(g *damageGroup, factor float64, boosted bool) {
	p := g.drill
	blood := p.blood && p.readied || f.rewards.consumeBlood(p.blood)
	sand := p.sand && p.readied || f.rewards.consumeSand(p.sand)
	f.coating(g, factor, blood, sand)
	if boosted {
		for range 2 {
			f.coating(g, factor*echoFactor, blood, sand)
		}
	}
}

func (f *fight) coating(g *damageGroup, factor float64, blood, sand bool) {
	p := g.drill
	if blood {
		before := f.charges.primed
		f.charges.primed = false
		f.resolveStrike(g, factor*p.slash, 100, 0)
		f.charges.primed = before
		p.extras++
	}
	if !sand {
		return
	}
	p.extras++
	f.miniDisk(g, factor*p.disk)
	for i := 1; p.diskPeriod > 0 && float64(i)*p.diskPeriod < p.diskContact-timeEpsilon; i++ {
		at := f.now + float64(i)*p.diskPeriod
		if at <= f.seconds+timeEpsilon {
			f.queueAttack(scheduledAttack{at: at, hit: g, factor: factor * p.disk, disk: true})
		}
	}
}

func (f *fight) miniDisk(g *damageGroup, factor float64) {
	g.drill.diskHits++
	g.armour.disk = true
	f.extraStrike(g, factor)
	g.armour.disk = false
}

func (p *perforate) report(s map[string]float64, index int) float64 {
	prefix := fmt.Sprintf("Group%d", index)
	s[prefix+"Stabs"] = p.stabs
	s[prefix+"FinalStrikes"] = p.finishers
	s[prefix+"FinalRepeats"] = p.repeats
	s[prefix+"DrillContacts"] = p.contacts
	s[prefix+"CoatingHits"] = p.extras
	if p.diskHits > 0 {
		s[prefix+"SandDiskHits"] = p.diskHits
	}
	s[prefix+"DrillInterval"] = p.interval
	bleed := p.bleed.Mean(s["RotationSeconds"])
	s[prefix+"BleedDPS"] = math.Max(0, bleed)
	return bleed
}

// Одна цель может одновременно получать несколько кровотечений.
// Учитываем сильнейшую прибавку к получаемому урону один раз.
func woundEffect(groups []*damageGroup, parts []native.Contribution, s map[string]float64) float64 {
	pct := 0.
	for i, g := range groups {
		amount := g.bonus("OpenWound")
		if amount <= 0 || parts[i].Bleed <= 0 {
			continue
		}
		active := g.damage.BleedUptime(g.rate)
		if g.drill != nil {
			active = g.drill.bleed.ActiveFraction(s["RotationSeconds"])
		} else if g.series != nil && g.series.blood != nil {
			active = g.series.blood.ActiveFraction(s["RotationSeconds"])
		}
		pct = max(pct, active*amount)
	}
	if pct > 0 {
		s["OpenWoundTakenPct"] = pct
	}
	return pct / 100
}
