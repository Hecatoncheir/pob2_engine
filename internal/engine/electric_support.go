package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// KeywordPopups, PrimedElectrocution, и описание поддержки
// targets_electrocuted_by_you_gain_1_jolt_per_second в снимке 27398086.
var overloadThresholds = [...]float64{40, 50, 60, 70}

const joltLimit = 6

func enemyRank(m build.Model) int {
	switch {
	case m.Config["enemyUnique"].Value == "true":
		return 3
	case m.Config["enemyRare"].Value == "true":
		return 2
	case m.Config["enemyMagic"].Value == "true":
		return 1
	default:
		return 0
	}
}

// Готовность проверяется до попадания. Умение может вызвать
// электризацию по накоплению от другого навыка без собственного вклада.
func (v *shockEvents) overload(d native.SkillDamage) bool {
	if v.primed <= 0 || v.amount+timeEpsilon < v.threshold*v.primed/100 {
		return false
	}
	if !d.Mods.Resolve("CanOverload", nil).Known {
		return false
	}
	if v.hits.take(min(1, d.ExpectedHits())) == 0 {
		return false
	}
	v.overloads++
	return true
}

type joltState struct {
	next, until, tail, expires float64
	stacks, peak, gained, pct  float64
}

func (j *joltState) start(now, duration, pct float64) {
	j.advance(now)
	if pct <= 0 && j.stacks == 0 {
		return
	}
	j.until = now + duration
	j.tail = duration
	j.expires = j.until + j.tail
	j.next = 0
	if pct > 0 {
		j.pct = pct
		j.next = now + 1
	}
}

func (j *joltState) advance(now float64) {
	if j.next > 0 && j.next <= min(now, j.until)+timeEpsilon {
		ticks := 1 + math.Floor(min(now, j.until)-j.next+timeEpsilon)
		gain := min(ticks, joltLimit-j.stacks)
		j.next += ticks
		j.stacks += gain
		j.gained += gain
		j.peak = max(j.peak, j.stacks)
	}
	if now+timeEpsilon >= j.expires {
		j.stacks = 0
		j.next = 0
	}
}

func (j *joltState) consume(now float64) {
	j.advance(now)
	j.next = 0
	j.expires = now + j.tail
}

func (j *joltState) apply(d native.SkillDamage) native.SkillDamage {
	if j.stacks == 0 || d.Stats["LightningAverage"] == 0 {
		return d
	}
	d.Mods = slices.Clone(d.Mods)
	d.Mods.Add("LightningTaken", modifier.Base, j.stacks*j.pct, "rotation.jolt")
	return d
}

func (v *shockEvents) reportSupports(s map[string]float64) {
	if v.overloads > 0 {
		s["OverloadTriggers"] = v.overloads
	}
	if v.jolt.pct <= 0 {
		return
	}
	s["JoltPeak"] = v.jolt.peak
	s["JoltApplied"] = v.jolt.gained
	s["JoltRemaining"] = v.jolt.stacks
	s["JoltPeakLightningTakenPct"] = v.jolt.pct * v.jolt.peak
}
