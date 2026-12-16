package engine

import (
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const surgeGem = "Metadata/Items/Gem/SkillGemAscendancyInfuseWeapon"

// Одно расходование даёт одновременно огонь, холод и молнию. Одна
// подходящая атака тратит по одному усилению каждого вида с этого оружия.
type surgeState struct {
	limit, duration, gained, spent, expired float64
	expiry                                  [6]float64
	count                                   int
	level                                   int
	hits                                    float64
}

func (v *surgeState) setup(m build.Model, r *calculation.Result) {
	for _, element := range []string{"Fire", "Cold", "Lightning"} {
		if r.Modifiers.Resolve(element+"SurgePerCharge", nil).Base != 1 {
			return
		}
	}
	data := clientmeta.Actions(surgeGem)[0].Root.Parts[0].Stats
	v.duration = data["base_skill_effect_duration"] / 1000
	v.limit = min(float64(len(v.expiry)), data["maximum_number_of_instilling_stacks"])
	v.level = int(configured(m, "surgeLevel", 0))
	if group := grantedGroup(m, surgeGem); group > 0 {
		v.level = m.Groups[group-1].Gems[0].Level
	}
	v.hits = configured(m, "surgeHits", 0)
	r.Stats["SurgeLimitPerElement"], r.Stats["SurgeDuration"] = v.limit, v.duration
}

func (v *surgeState) pop() {
	copy(v.expiry[:], v.expiry[1:])
	v.count--
}

func (v *surgeState) expire(at float64) {
	for v.count > 0 && v.expiry[0] <= at+timeEpsilon {
		v.expired++
		v.pop()
	}
}

func (v *surgeState) gain(at, n float64) {
	if v.limit <= 0 || n <= 0 {
		return
	}
	v.expire(at)
	for range int(min(n, v.limit)) {
		if v.count == int(v.limit) {
			v.pop()
		}
		v.expiry[v.count] = at + v.duration
		v.count++
		v.gained++
	}
}

func (v *surgeState) use(g *damageGroup, now float64) bool {
	v.expire(now)
	if v.count == 0 || g.automatic || g.damage.Stats["WeaponPhysicalMax"] <= 0 || !clientmeta.HasTag(g.id, "Attack") || !clientmeta.HasTag(g.id, "Projectile") || clientmeta.HasTag(g.id, "Melee") {
		return false
	}
	v.pop()
	v.spent++
	return true
}

func (v *surgeState) blast(g *damageGroup) {
	if v.hits <= 0 || v.level < 1 || v.level > 40 {
		return
	}
	action := clientmeta.Actions(surgeGem)[0].Root
	base := g.damage
	base.Stats = maps.Clone(base.Stats)
	base.Stats["LinkedLevel"] = float64(v.level)
	for _, part := range action.Parts {
		d := linkedHit{}.hit(base, action, part)
		result := d.Calculate(1, nil)
		g.surgeDamage += v.hits * result.Hits
		g.extraParts.AddScaled(result.Parts, v.hits)
	}
}

func (v *surgeState) report(r *calculation.Result, groups []*damageGroup, seconds float64) {
	if v.limit <= 0 {
		return
	}
	s := r.Stats
	s["SurgesGainedPerElement"], s["SurgesUsedPerElement"], s["SurgesExpiredPerElement"] = v.gained, v.spent, v.expired
	s["SurgesRemainingPerElement"] = float64(v.count)
	if v.spent <= 0 {
		return
	}
	if v.level < 1 || v.level > 40 {
		missing(r, "surgeLevel", "Укажите уровень стихийного всплеска от 1 до 40.")
	}
	if v.hits <= 0 {
		missing(r, "surgeHits", "Сколько исходных снарядов завершает полёт у цели? Разделившиеся снаряды не вызывают всплеск.")
	}
	for _, g := range groups {
		g.surgeDPS = g.surgeDamage / math.Max(seconds, timeEpsilon)
		s["SurgeDPS"] += g.surgeDPS
	}
	assumption(r, "tree.surges", "Урон взрывов оценён по оружию и характеристикам исходной атаки. В конце полёта учитываются только указанные попадания, без повторного запуска от разветвлений.")
}
