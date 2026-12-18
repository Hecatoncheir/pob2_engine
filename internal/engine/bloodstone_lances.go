package engine

import (
	"fmt"
	"math"
	"regexp"
	"strconv"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	shatteringSpite = "ShatteringSpitePlayer"
	shatteringGem   = "Metadata/Items/Gems/SkillGemShatteringSpite"
	bloodstoneLimit = 30
)

var shatteringGrant = regexp.MustCompile(`^(?:Grants Skill: Level ([0-9]+) Shattering Spite|Дарует умение: Разбивающая злоба ([0-9]+)-го уровня)$`)
var spearPresenceArea = regexp.MustCompile(`^(?:([0-9]+)% increased Presence Area of Effect|([0-9]+)% увеличение области действия присутствия)$`)

func shatteringItemLine(m build.Model, r *calculation.Result, line, source string, e equipment) bool {
	if !e.matchesWeapon("spear") {
		return false
	}
	line = trimImplicit(line)
	switch line {
	// StatDescriptions, spear_skills_inflict_bloodstone_lance_on_hit.
	case "Spear Skills inflict a Bloodstone Lance on Hit, up to a maximum of 30 on each target",
		"Умения копий накладывает кровавое копье при нанесении удара, вплоть до максимума в 30 на каждой цели":
		r.Modifiers.Add("BloodstoneLanceLimit", modifier.Base, bloodstoneLimit, source)
		return true
	}
	if level := shatteringLineValue(shatteringGrant, line); level > 0 && level <= 40 {
		g := calculation.GrantedSkill{ID: shatteringGem, Name: "Разбивающая злоба", Group: grantedGroup(m, shatteringGem)}
		r.Granted = append(r.Granted, g)
		r.Stats["ShatteringGrantedLevel"] = float64(level)
		return true
	}
	if pct := shatteringLineValue(spearPresenceArea, line); pct > 0 {
		r.Modifiers.Add("PresenceArea", modifier.Increase, float64(pct), source)
		return true
	}
	return false
}

func shatteringLineValue(pattern *regexp.Regexp, line string) int {
	match := pattern.FindStringSubmatch(line)
	if len(match) != 3 {
		return 0
	}
	value, _ := strconv.Atoi(match[1] + match[2])
	return value
}

func shatteringStats(g build.Gem, r *calculation.Result, source string) {
	p := clientmeta.Actions(g.ID)[0].Root.Parts[0]
	r.Modifiers.Add("DamagingMagnitude", modifier.More, p.Value(g.Level, "active_skill_damaging_ailment_effect_+%_final"), source)
	if p.Has("life_leech_also_recovers_based_on_elemental_damage_types") {
		r.Modifiers.Add("ElementalLifeLeech", modifier.Base, 1, source)
	}
}

type bloodstoneLances struct {
	limit, initial, current, gained, consumed, overflow float64
	hits                                                remainder
}

func (v *bloodstoneLances) setup(m build.Model, r *calculation.Result) {
	v.limit = min(bloodstoneLimit, r.Modifiers.Resolve("BloodstoneLanceLimit", nil).Base)
	if v.limit <= 0 {
		return
	}
	v.initial = math.Floor(min(v.limit, max(0, configured(m, "initialBloodstoneLances", 0))))
	v.current = v.initial
}

func (v *bloodstoneLances) hit(g *damageGroup) {
	if v.limit <= 0 || g.shattering != nil || g.minion || !clientmeta.HasTag(g.id, "Spear") {
		return
	}
	n := v.hits.take(g.damage.ExpectedHits())
	added := min(v.limit-v.current, n)
	v.current += added
	v.gained += added
	v.overflow += n - added
}

func (v *bloodstoneLances) report(s map[string]float64) {
	if v.limit <= 0 {
		return
	}
	s["BloodstoneLanceLimit"], s["BloodstoneLancesInitial"] = v.limit, v.initial
	s["BloodstoneLancesGained"], s["BloodstoneLancesConsumed"] = v.gained, v.consumed
	s["BloodstoneLancesRemaining"], s["BloodstoneLanceOverflow"] = v.current, v.overflow
}

type shatteringAttack struct {
	minLances                                                  float64
	radius, distance, reach, morePerLance, areaPerLance, leech float64
	explosions, lastRadius, lastArea, lastLances, leechBlasts  float64
	leechActive                                                float64
}

func (g *damageGroup) prepareShattering(m build.Model, r *calculation.Result, gem build.Gem, a *attackSeries) {
	root := clientmeta.Actions(g.id)[0].Root
	value := func(key string) float64 { return a.part.Value(gem.Level, key) }
	area := g.damage.Mods.Resolve("PresenceArea", nil).Apply(1, modifier.Exact)
	reach := clientmeta.Hazards().Presence * math.Sqrt(max(0, area)) * value("shattering_spite_%_of_presence_radius") / 100
	g.shattering = &shatteringAttack{
		minLances:    math.Ceil(min(bloodstoneLimit, max(0, configured(m, "shatteringMinLances", 0)))),
		radius:       (value("active_skill_base_area_of_effect_radius") + root.QualityBonus(gem.Quality, "active_skill_base_area_of_effect_radius")) / 10,
		distance:     configured(m, "presenceDistance", configured(m, "enemyDistance", 0)),
		reach:        reach,
		morePerLance: value("damage_per_bloodstone_lance_+%_final"),
		areaPerLance: value("shattering_spite_area_+%_per_lance_with_at_least_5_lances"),
		leech:        value("shattering_spite_life_leech_%_with_10_lances"),
	}
	g.series = a
	g.damage.Target.HitsPerUse = 1
	a.blood = &native.BleedSeries{}
	if g.bonus("BloodstoneLanceLimit") == 0 {
		diagnostic(r, "missing", "skill.ShatteringSpite.weapon", "Наденьте копьё со свойством наложения кровавых копий.")
	}
	assumption(r, "attack.shattering", "Учитываются копья на выбранной цели. Они сохраняются до взрыва. Попадания по вторичным целям и пересечение соседних взрывов требуют отдельного сценария.")
}

func (v *shatteringAttack) ready(lances float64) bool {
	return v == nil || lances >= v.minLances
}

func (f *fight) shatterLances(g *damageGroup, factor float64) {
	v, lances := g.shattering, &f.bloodstone
	if lances.current <= 0 || v.distance > v.reach+timeEpsilon {
		return
	}
	count := lances.current
	lances.current, lances.consumed = 0, lances.consumed+count
	v.explosions++
	v.lastLances, v.lastArea = count, 0
	if count >= 5 {
		v.lastArea = count * v.areaPerLance
	}
	area := g.damage.Mods.Resolve("SkillArea", nil)
	area.Increased += v.lastArea
	v.lastRadius = v.radius * math.Sqrt(max(0, area.Apply(1, modifier.Exact)))
	if count >= 10 {
		v.leechActive = v.leech
		v.leechBlasts++
	}
	f.strikeOnce(g, factor*(1+count*v.morePerLance/100))
	v.leechActive = 0
}

func (v *shatteringAttack) report(s map[string]float64, index int) {
	if v == nil {
		return
	}
	prefix := fmt.Sprintf("Group%dShattering", index)
	s[prefix+"Explosions"], s[prefix+"LastLances"] = v.explosions, v.lastLances
	s[prefix+"ReachMetres"], s[prefix+"BaseRadiusMetres"] = v.reach, v.radius
	s[prefix+"LastAreaPct"], s[prefix+"LastRadiusMetres"] = v.lastArea, v.lastRadius
	s[prefix+"LeechExplosions"] = v.leechBlasts
}
