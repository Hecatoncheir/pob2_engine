package engine

import (
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	skewerAction    = "SkewerPlayer"
	sandScourAction = "ChannelledSandScourPlayer"
	swordDual       = "sword.dual"
)

type swordStrikeState struct {
	landed                    remainder
	contacts, disks           int
	hold, crush               bool
	blindMS, blindPct, chance float64
}

func swordStrike(id string) bool { return id == skewerAction || id == sandScourAction }

func swordStrikeStats(r *calculation.Result, gem build.Gem, main, off equipment, source, effect string) {
	if !swordStrike(effect) {
		return
	}
	root := clientmeta.Actions(gem.ID)[0].Root
	if root.ID == sandScourAction {
		bonus := root.QualityBonus(gem.Quality, "active_skill_hit_damage_stun_multiplier_+%_final")
		r.Modifiers.Add("StunBuildup", modifier.More, bonus, source)
		r.Stats["SandScourStunBonusPct"] = bonus
	}
	if !off.matchesWeapon("sword") {
		return
	}
	recordOffHand(r.Stats, *main.weapon, *off.weapon)
	basicLocalDamage(r, false)
	more := root.Parts[0].Value(gem.Level, "active_skill_damage_+%_final_while_dual_wielding")
	r.Modifiers.Add("Damage.attack", modifier.More, more, swordDual)
}

func (g *damageGroup) prepareSwordStrike(m build.Model, r *calculation.Result, a *attackSeries) {
	g.series = a
	g.basic = &basicSeries{swordStrike: &swordStrikeState{}}
	if g.damage.Stats["OffHandSpeed"] > 0 {
		if !g.prepareOtherHand(r) {
			return
		}
		assumption(r, "sword.dual", "Оба меча бьют за одно применение. Время атаки усреднено по рукам. Урон и критический шанс рассчитаны отдельно для каждой руки.")
	}
	if a.id == sandScourAction {
		g.prepareSandScour(m, r)
	}
}

func (g *damageGroup) swordStrikeTime() float64 {
	main := 1 / g.damage.Stats["Speed"]
	if rate := g.basic.off.Stats["Speed"]; rate > 0 {
		return (main + 1/rate) / 2
	}
	return main
}

func (g *damageGroup) prepareSandScour(m build.Model, r *calculation.Result) {
	a, b := g.series, g.basic
	v := b.swordStrike
	v.hold = m.Config["holdSandScour"].Value == "true"
	chance := a.part.Value(a.level, "global_chance_to_blind_on_hit_%")
	v.chance, v.blindMS, v.blindPct = blindStats(m, g.damage.Mods, chance)
	disk := a.other
	v.disks = int(disk.Value(a.level, "sand_disk_base_number_of_disks_to_create"))
	v.contacts = min(v.disks, int(configured(m, "sandScourDisks", 1)))
	b.wavePct = disk.Damage[a.level] / 100
	b.diskInterval = disk.Value(a.level, "sand_disk_hit_frequency_ms") / 1000
	duration := g.damage.Mods.Resolve("SkillDuration", nil).Apply(disk.Value(a.level, "base_skill_effect_duration")/1000, modifier.Exact)
	if v.disks <= 0 || b.diskInterval <= 0 || b.wavePct <= 0 || duration <= 0 {
		v.contacts = 0
		warn(r, "sword.sand", "Нет параметров песчаного диска для этого уровня.")
		return
	}
	b.diskSeconds = min(duration, configured(m, "sandDiskContactSeconds", b.diskInterval))
	r.Stats["SandScourDiskDuration"] = duration
	r.Stats["SandScourDiskInterval"] = b.diskInterval
	r.Stats["SandScourBlindChance"] = v.chance
	assumption(r, "sword.sand", "По умолчанию цель касается одного диска один раз. Диски используют основную руку. Удержание для смены стойки задаётся отдельно. Перемещение и прерывание другой атаки не моделируются.")
}

func (g *damageGroup) swordStunSource() bool {
	if g.basic == nil || g.basic.swordStrike == nil {
		return false
	}
	return g.series.id == skewerAction || g.series.primed
}

func (f *fight) deliverSwordStrike(g *damageGroup, factor float64) {
	b := g.basic
	stunned := f.gains.stuns
	f.basicHand(g, false, factor, false)
	if b.off.Stats != nil {
		g.series.secondaryHits++
		f.basicHand(g, true, factor, false)
	}
	if g.series.id != sandScourAction {
		return
	}
	v := b.swordStrike
	if v.hold {
		if b.charged || f.gains.stuns > stunned {
			f.rewards.sand = true
			f.gems.add("SandScourSandStances", 1)
		} else {
			f.gems.add("SandScourReadyStances", 1)
		}
	}
	if b.charged {
		b.charged = false
		f.gems.add("SandScourDisksCreated", float64(v.disks))
		for range v.contacts {
			f.sandDisk(g, factor)
		}
	}
}

// Диск использует свой набор параметров без множителя взмаха двумя мечами.
func (f *fight) sandScourDisk(g *damageGroup, factor float64) {
	main, other := g.damage, g.armour.alternate
	g.damage = g.diskDamage(main)
	g.armour.alternate = g.diskDamage(other)
	g.basic.disks++
	g.series.secondaryHits++
	f.resolveStrike(g, factor, 0, 0)
	g.damage, g.armour.alternate = main, other
}

func (g *damageGroup) diskDamage(d native.SkillDamage) native.SkillDamage {
	if d.Stats == nil {
		return d
	}
	d = g.coatingDamage(d, g.basic.wavePct)
	d.Mods = slices.DeleteFunc(d.Mods, func(m modifier.Modifier) bool { return m.Source == swordDual })
	return bladeHand(d, false, false)
}

func (f *fight) swordContact(g *damageGroup) {
	if g.basic == nil || g.basic.swordStrike == nil || g.armour.disk {
		return
	}
	v := g.basic.swordStrike
	if v.landed.take(g.damage.ExpectedHits()) == 0 {
		return
	}
	if g.series.id == skewerAction {
		f.inflictWeakness(g)
		return
	}
	if v.chance > 0 && g.flashHits.take(v.chance/100) > 0 {
		f.gains.blind.start(f.now, f.seconds, v.blindMS, v.blindPct)
	}
	v.crush = true
}

func (f *fight) sandScourCrush(g *damageGroup) bool {
	if g.basic == nil || g.basic.swordStrike == nil || g.armour.disk {
		return false
	}
	v := g.basic.swordStrike
	landed := v.crush
	v.crush = false
	if !landed || !f.charges.primed {
		return false
	}
	f.charges.primed = false
	f.heavyStun(g)
	f.meleeStunEnergy(g, 0, 1)
	f.gems.add("SandScourCrushes", 1)
	return true
}
