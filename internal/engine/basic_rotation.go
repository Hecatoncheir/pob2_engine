package engine

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Время применения берём у следующей руки. Само переключение происходит
// только после успешной оплаты и завершения атаки.
type basicSeries struct {
	swordStrike                                 *swordStrikeState
	off                                         native.SkillDamage
	ambush                                      bool
	ambushFactor                                float64
	readied                                     bool
	blood                                       bool
	wavePct, diskSeconds, diskInterval          float64
	throw, charged                              bool
	mainHits, offHits, waves, disks, explosions int
}

func (g *damageGroup) prepareBasic(m build.Model, r *calculation.Result, a *attackSeries, parts []clientmeta.Part) {
	b := &basicSeries{}
	g.series = a
	g.basic = b
	if g.damage.Stats["OffHandSpeed"] > 0 {
		if !g.prepareOtherHand(r) {
			return
		}
		assumption(r, "attack.hands", "Руки чередуются с первого удара основной рукой. Для каждой используются её время атаки, урон и шанс критического удара. Состояния, кроме кровотечения, оцениваются по основной руке.")
	}
	switch a.id {
	case "MeleeDaggerDaggerPlayer":
		b.ambush = m.Config["inStealth"].Value == "true"
		b.ambushFactor = 1 + a.part.Value(a.level, "active_skill_damage_+%_final_while_dual_wielding_when_ambushing")/100
	case "Melee1HSwordPlayer", "Melee2HSwordPlayer", "MeleeSwordSwordPlayer":
		b.sword(m, r, a, parts, g.damage.Mods)
	case "SpearThrowPlayer":
		b.throw = true
		a.follow = &followup{normal: g.areaFollowup(a.other)}
		assumption(r, "attack.throw", "При затрате заряда ярости цель получает прямое попадание и один взрыв в конце полёта.")
	}
}

func (b *basicSeries) sword(m build.Model, r *calculation.Result, a *attackSeries, parts []clientmeta.Part, mods modifier.List) {
	b.readied = m.Config["usedReadied"].Value == "true"
	if !b.readied {
		return
	}
	blood := m.Config["onBloodStance"].Value == "true"
	sand := m.Config["onSandStance"].Value == "true"
	if blood && sand {
		warn(r, "attack.stance", "Выберите одну стойку для волны меча. Учтён только основной удар.")
		b.readied = false
		return
	}
	p := parts[1]
	if blood {
		p = parts[2]
		b.blood = p.Has("attacks_inflict_bleeding_on_hit")
		a.blood = &native.BleedSeries{}
	}
	if sand {
		p = parts[3]
		duration := mods.Resolve("SkillDuration", nil).Apply(p.Value(a.level, "base_skill_effect_duration")/1000, modifier.Exact)
		b.diskInterval = p.Value(a.level, "sand_disk_hit_frequency_ms") / 1000
		b.diskSeconds = min(duration, configured(m, "sandDiskContactSeconds", duration))
		if b.diskInterval <= 0 || duration <= 0 {
			warn(r, "attack.sand", "Нет интервала или длительности попаданий песчаного диска.")
			b.readied = false
			return
		}
		r.Stats["ReadiedDiskDuration"] = duration
		r.Stats["ReadiedDiskInterval"] = b.diskInterval
		assumption(r, "attack.sand", "До выхода цели из области диска учитывается первый контакт и последующие попадания по интервалу клиента. По умолчанию цель остаётся в области до конца действия.")
	}
	b.wavePct = p.Damage[a.level] / 100
	if b.wavePct <= 0 {
		warn(r, "attack.readied", "Нет коэффициента урона для выбранной стойки и уровня.")
		b.readied = false
		return
	}
	if b.off.Stats != nil {
		assumption(r, "attack.readied.dual", "При двух мечах принята одна волна или один диск от каждой руки с попаданием по той же цели.")
	}
	assumption(r, "attack.readied", "Стойка готовности задана на первое применение. Повторная подготовка во время серии не предполагается.")
}

func (b *basicSeries) report(s map[string]float64, index int) {
	prefix := fmt.Sprintf("Group%d", index)
	s[prefix+"MainHandHits"] = float64(b.mainHits)
	s[prefix+"OffHandHits"] = float64(b.offHits)
	s[prefix+"ReadiedWaves"] = float64(b.waves)
	s[prefix+"ReadiedDiskHits"] = float64(b.disks)
	s[prefix+"SpearExplosions"] = float64(b.explosions)
}

func (b *basicSeries) otherHand(uses float64) bool {
	return b.off.Stats != nil && int(uses)%2 == 1
}

func (f *fight) basicStrike(g *damageGroup, factor float64) {
	b := g.basic
	if b.swordStrike != nil {
		f.deliverSwordStrike(g, factor)
		return
	}
	if b.ambush {
		b.ambush = false
		f.basicHand(g, false, factor, true)
		f.basicHand(g, true, factor, true)
		g.series.secondaryHits++
	} else {
		f.basicHand(g, b.otherHand(g.uses-1), factor, false)
	}
	if b.charged {
		b.charged = false
		b.explosions++
		f.followupHit(g, g.series.follow.normal, factor)
	}
	if b.readied {
		b.readied = false
		f.readiedSlash(g, factor)
	}
}

func (f *fight) basicHand(g *damageGroup, other bool, factor float64, ambush bool) {
	b := g.basic
	if other {
		b.offHits++
	} else {
		b.mainHits++
	}
	if !other && !ambush {
		f.resolveStrike(g, factor, 0, 0)
		return
	}
	f.strikeHand(g, other, factor, 0, 0, ambush)
}

// Шкалу меняем до округления диапазона. Пересчёт по отношению
// двух коэффициентов после округления искажает слабые попадания.
func (g *damageGroup) handDamage(d native.SkillDamage, other bool, pct float64, ambush bool) native.SkillDamage {
	if d.Stats == nil {
		return d
	}
	if pct > 0 {
		d = g.coatingDamage(d, pct)
	}
	if ambush {
		d.Mods = slices.Clone(d.Mods)
		d.Mods.Add("Damage.attack", modifier.More, 100*(g.basic.ambushFactor-1), "attack.ambush")
	}
	return bladeHand(d, other, ambush)
}

func (g *damageGroup) coatingDamage(d native.SkillDamage, pct float64) native.SkillDamage {
	d.Mods = slices.Clone(d.Mods)
	d.Stats = maps.Clone(d.Stats)
	d.Stats["AttackDamagePct"] = pct
	if g.cyclone != nil && g.cyclone.bloodCold && g.basic.blood {
		d.Mods.Add("ColdBleed", modifier.Base, 1, "attack.cyclone.wave")
	}
	for i, v := range d.Mods {
		if v.Stat == "Damage.attack" && strings.HasSuffix(v.Source, "."+g.series.id) {
			d.Mods[i].Value = pct - 100
			break
		}
	}
	return d
}

func (f *fight) strikeHand(g *damageGroup, other bool, factor, bleed, pct float64, ambush bool) {
	main, alternate := g.damage, g.armour.alternate
	if other && pct == 0 && !ambush {
		g.damage = g.basic.off
	} else {
		g.damage = g.handDamage(main, other, pct, ambush)
	}
	g.armour.alternate = g.handDamage(alternate, other, pct, ambush)
	f.resolveStrike(g, factor, bleed, 0)
	g.damage, g.armour.alternate = main, alternate
}

func (f *fight) readiedSlash(g *damageGroup, factor float64) {
	b := g.basic
	if b.diskInterval > 0 {
		f.sandDisk(g, factor)
	} else {
		f.waveHit(g, factor, false)
	}
}

func (f *fight) waveHit(g *damageGroup, factor float64, disk bool) {
	b := g.basic
	chance := 0.
	if b.blood {
		chance = 100
	}
	for _, other := range []bool{false, true} {
		if other && b.off.Stats == nil {
			break
		}
		if disk {
			b.disks++
		} else {
			b.waves++
		}
		g.series.secondaryHits++
		f.strikeHand(g, other, factor, chance, b.wavePct, false)
	}
}

func (f *fight) sandDisk(g *damageGroup, factor float64) {
	b := g.basic
	n := int(math.Ceil(b.diskSeconds/b.diskInterval - timeEpsilon))
	for i := range n {
		at := f.now + float64(i)*b.diskInterval
		if at > f.seconds+timeEpsilon {
			break
		}
		if i == 0 {
			f.diskHit(g, factor)
		} else {
			f.queueAttack(scheduledAttack{at: at, hit: g, factor: factor, disk: true})
		}
	}
}

func (f *fight) diskHit(g *damageGroup, factor float64) {
	before := f.charges.primed
	f.charges.primed = false
	g.armour.disk = true
	if g.basic.swordStrike != nil {
		f.sandScourDisk(g, factor)
	} else {
		f.waveHit(g, factor, true)
	}
	g.armour.disk = false
	f.charges.primed = before
}

func (g *damageGroup) prepareOtherHand(r *calculation.Result) bool {
	b := g.basic
	b.off = bladeHand(g.damage, true, false)
	if b.off.Stats["Speed"] <= 0 {
		warn(r, "attack.hands", "Нет скорости для удара второй рукой.")
		return false
	}
	g.damage.Stats["OffHandAverageDamage"] = b.off.Stats["AverageDamage"]
	g.damage.Stats["OffHandAttackSeconds"] = 1 / b.off.Stats["Speed"]
	g.damage.Stats["OffHandCritChance"] = b.off.Stats["CritChance"]
	g.series.blood = &native.BleedSeries{}
	return true
}
