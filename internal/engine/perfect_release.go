package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Совершенство принадлежит персонажу. Неудачный выпуск даже другой
// поддерживаемой атаки с идеальным моментом сбрасывает накопление.
type perfectionBuff struct {
	expires            []float64
	peak, gained, lost float64
}

func (b *perfectionBuff) expire(now float64) {
	b.expires = slices.DeleteFunc(b.expires, func(t float64) bool { return t <= now+timeEpsilon })
}

func (b *perfectionBuff) release(now float64, perfect bool, n int) {
	b.expire(now)
	if !perfect {
		b.lost += float64(len(b.expires))
		b.expires = nil
		return
	}
	rules := clientmeta.Perfection()
	for range n {
		if len(b.expires) >= rules.Limit {
			b.expires = b.expires[1:]
		}
		b.expires = append(b.expires, now+rules.Seconds)
		b.gained++
	}
	b.peak = max(b.peak, float64(len(b.expires)))
}

func (b *perfectionBuff) factor(now float64) float64 {
	if len(b.expires) == 0 {
		return 1
	}
	b.expire(now)
	return 1 + float64(len(b.expires))*clientmeta.Perfection().More/100
}

func (b *perfectionBuff) report(s map[string]float64) {
	if b.gained == 0 {
		return
	}
	s["PerfectionGained"] = b.gained
	s["PerfectionPeak"] = b.peak
	s["PerfectionLost"] = b.lost
}

type timedRelease struct {
	perfect, initialFreeze, nearby bool
	normal, frozen, bell           *childAttack
	uses, consumed                 float64
	aim                            remainder
}

func (g *damageGroup) prepareTiming(m build.Model, r *calculation.Result) {
	s := g.damage.Stats
	level := int(s["ChannelLevel"])
	if level <= 0 || s["DetonatingStageLimit"] > 0 || (s["RaisedShield"] > 0 && s["PerfectDrawSeconds"] == 0) {
		return
	}
	a := clientmeta.Actions(g.id)[0].Root
	v := &timedRelease{perfect: s["PerfectRelease"] > 0, initialFreeze: m.Config["enemyFrozen"].Value == "true", nearby: configured(m, "nearbyEnemies", 0) > 0}
	g.timing = v
	if !v.perfect {
		return
	}
	if g.bonus("GainPerfection") > 0 {
		assumption(r, "rotation.perfection", "Совершенство действует с момента успешного выпуска. При достижении предела обновляется самая старая ступень.")
	}
	switch a.ID {
	case drawDash:
		g.prepareDrawSlash(a, level)
	case "SnipePlayer":
		v.normal = g.timedChild(a.Parts[1], level)
		v.frozen = g.timedChild(a.Parts[2], level)
	case "GatheringStormPlayer":
		if v.nearby {
			v.normal = g.timedChild(a.Parts[2], level)
		}
	}
}

// Для следующей части пересчитываем собственное преобразование физического
// урона. Сохраняем те же поддержки, но не множитель первой части.
func (g *damageGroup) timedChild(part clientmeta.Part, level int) *childAttack {
	return g.childPart(part, level, nil)
}

func (g *damageGroup) partBase() native.SkillDamage {
	d := g.damage
	d.Mods = slices.DeleteFunc(slices.Clone(d.Mods), func(v modifier.Modifier) bool {
		return v.Stat == "Damage.attack" && strings.HasPrefix(v.Source, fmt.Sprintf("gem.%d.1.", g.index))
	})
	return d
}

func (g *damageGroup) childPart(part clientmeta.Part, level int, extra modifier.List) *childAttack {
	d := g.partBase()
	d.Mods = append(d.Mods, extra...)
	tags := []string{"Attack", "Hit", "Area"}
	if part.Has("attack_is_melee_override") || part.ID == drawSlash || strings.HasPrefix(part.ID, "GatheringStorm") || part.ID == "TempestBellShockwavePlayer" {
		tags = append(tags, "Melee")
	}
	a := clientmeta.Action{ID: part.ID, Kind: "attack", Parts: []clientmeta.Part{part}, Tags: tags}
	damage := partDamage(d, a, level)
	hit := &damageGroup{index: g.index, id: part.ID, damage: damage, automatic: true, grantedAttack: true, life: g.life, mana: g.mana}
	child := &childAttack{hit: hit}
	g.children = append(g.children, child)
	return child
}

func (f *fight) releaseTimed(g *damageGroup, factor float64) {
	v := g.timing
	factor *= f.tasalio(g, v.perfect)
	f.perfection.release(f.now, v.perfect, int(g.bonus("GainPerfection")))
	f.strikeOnce(g, factor)
	if !v.perfect {
		return
	}
	v.uses++
	hits := min(1, g.damage.ExpectedHits())
	if hits <= 0 {
		return
	}
	if pct := g.bonus("PerfectEndurance"); pct > 0 {
		f.charges.grant(f.now, g, endurance, g.support.perfectCharges.take(hits*pct/100))
	}
	child := v.normal
	if v.frozen != nil && f.useFrozenShot(v, hits) {
		v.consumed++
		child = v.frozen
	}
	if child != nil {
		child.casts++
		f.extraStrike(child.hit, factor)
	}
}

func (f *fight) useFrozenShot(v *timedRelease, hits float64) bool {
	fresh := f.frost.until > f.now
	initial := v.initialFreeze && !f.usedInitialFreeze
	if !(fresh || initial) || v.aim.take(hits) == 0 {
		return false
	}
	if fresh {
		f.consumeFreeze()
	} else {
		f.usedInitialFreeze = true
	}
	return true
}

func (g *damageGroup) reportTiming(s map[string]float64, prefix string) {
	if g.timing == nil {
		return
	}
	s[prefix+"PerfectReleases"] = g.timing.uses
	s[prefix+"FrozenExplosions"] = g.timing.consumed
}
