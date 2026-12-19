package engine

import (
	"maps"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const surgeGem = "Metadata/Items/Gem/SkillGemAscendancyInfuseWeapon"

func describeSurge(r *calculation.Result, g build.Gem, source string) {
	surgeStats(r, clientmeta.Actions(g.ID)[0].Root, "Surge", g.Level, g.Quality)
	warn(r, source, "Взрывы «Всплеска стихии» рассчитываются после расхода заряда с выбранным узлом восхождения и окончания полёта снарядов подходящей атаки. Камни поддержки всплеска и траектории снарядов пока не рассчитаны.")
}

func surgeStats(r *calculation.Result, a clientmeta.Action, prefix string, level, quality int) {
	const radius = "active_skill_base_area_of_effect_radius"
	part := a.Parts[0]
	mods := utilityModifiers(r)
	area := mods.Resolve("SkillArea", nil)
	area.Increased += mods.Resolve("AttackArea", nil).Increased
	base := (part.Value(level, radius) + a.QualityBonus(quality, radius)) / 10
	r.Stats[prefix+"RadiusMetres"] = base * math.Sqrt(max(0, area.Apply(1, modifier.Exact)))
	if damage := part.Damage[level]; damage > 0 {
		r.Stats[prefix+"AttackDamagePct"] = damage / 100
	}
}

// Одно расходование даёт одновременно огонь, холод и молнию. Одна
// подходящая атака тратит по одному усилению каждого вида с этого оружия.
type surgeState struct {
	limit, duration, gained, spent, expired float64
	expiry                                  [10]float64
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
	a := clientmeta.Actions(surgeGem)[0].Root
	v.configure(a)
	v.level = int(configured(m, "surgeLevel", 0))
	quality := 0
	if group := grantedGroup(m, surgeGem); group > 0 {
		g := m.Groups[group-1].Gems
		v.level, quality = g[0].Level, g[0].Quality
		if slices.ContainsFunc(g[1:], func(s build.Gem) bool { return s.Enabled }) {
			warn(r, "rotation.surge", "Камни поддержки «Всплеска стихии» пока не учтены.")
		}
	}
	v.hits = configured(m, "surgeHits", 0)
	r.Stats["SurgeLimitPerElement"], r.Stats["SurgeDuration"] = v.limit, v.duration
	surgeStats(r, a, "Surge", v.level, quality)
}

func (v *surgeState) configure(a clientmeta.Action) {
	data := a.Parts[0].Stats
	v.duration = data["base_skill_effect_duration"] / 1000
	v.limit = min(float64(len(v.expiry)), data["maximum_number_of_instilling_stacks"])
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
	if v.count == 0 || g.automatic || g.damage.Stats["WeaponPhysicalMax"] <= 0 || !surgeProjectile(g.id) {
		return false
	}
	v.pop()
	v.spent++
	return true
}

func surgeProjectile(id string) bool {
	if ammo, ok := clientmeta.Ammo(id); ok {
		shot := ammo.Shot
		return shot.Has("Attack") && shot.Has("Projectile") && !shot.Has("Melee")
	}
	return clientmeta.HasTag(id, "Attack") && clientmeta.HasTag(id, "Projectile") && !clientmeta.HasTag(id, "Melee")
}

func (v *surgeState) blast(g *damageGroup) {
	g.surgeDamage += v.blastDamage(g, surgeGem, "")
}

func (v *surgeState) blastDamage(g *damageGroup, id, only string) float64 {
	if v.hits <= 0 || v.level < 1 || v.level > 40 {
		return 0
	}
	action := clientmeta.Actions(id)[0].Root
	base := g.damage
	base.Mods = withoutGemModifiers(base.Mods)
	base.Stats = maps.Clone(base.Stats)
	base.Stats["LinkedLevel"] = float64(v.level)
	var total float64
	for _, part := range action.Parts {
		if only != "" && only != part.ID {
			continue
		}
		d := linkedHit{}.hit(base, action, part)
		result := d.Calculate(1, nil)
		total += v.hits * result.Hits
		g.extraParts.AddScaled(result.Parts, v.hits)
	}
	return total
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
