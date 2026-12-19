package engine

import (
	"math"
	"regexp"
	"strconv"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const (
	chaosSurgeGem = "Metadata/Items/Gem/SkillGemChaoticInfusion"
	helixSpear    = "Metadata/Items/Weapons/OneHandWeapons/OneHandSpears/FourSpear13"
)

var chaosSurgeGrant = regexp.MustCompile(`^(?:Grants Skill: Level ([0-9]+) Chaotic (?:Surge|Infusion)|Дарует умение: Всплеск хаоса ([0-9]+)-го уровня)$`)

func itemGrantLevel(w equipment, pattern *regexp.Regexp) int {
	for _, row := range w.lines {
		if match := pattern.FindStringSubmatch(trimImplicit(row["text"].(string))); match != nil {
			level, _ := strconv.Atoi(match[1] + match[2])
			if level >= 1 && level <= 40 {
				return level
			}
		}
	}
	return 0
}

func (c *Calculator) prepareChaosSurge(m build.Model, r *calculation.Result) {
	w := c.held(m, "Weapon 1")
	if !w.isNamedUnique(helixSpear, "Spire of Ire", "Виток гнева") {
		return
	}
	group := grantedGroup(m, chaosSurgeGem)
	level := itemGrantLevel(w, chaosSurgeGrant)
	if level == 0 && group > 0 {
		level = m.Groups[group-1].Gems[0].Level
	}
	r.Stats["ChaosSurgeWeapon"] = 1
	r.Stats["ChaosSurgeGrantedLevel"] = float64(level)
	r.Granted = append(r.Granted, calculation.GrantedSkill{ID: chaosSurgeGem, Name: "Всплеск хаоса", Group: group})
}

func describeChaosSurge(r *calculation.Result, g build.Gem, source string) {
	surgeStats(r, clientmeta.Actions(g.ID)[0].Root, "ChaosSurge", g.Level, g.Quality)
	warn(r, source, "«Всплеск хаоса» дарует уникальное копьё «Виток гнева». Расчёт требует расхода заряда и окончания полёта снаряда дальней атаки. Камни поддержки всплеска и траектории снарядов пока не рассчитаны.")
}

func (v *surgeState) setupChaos(m build.Model, r *calculation.Result) {
	s := r.Stats
	if s["ChaosSurgeWeapon"] == 0 {
		return
	}
	a := clientmeta.Actions(chaosSurgeGem)[0].Root
	v.level, v.hits = int(s["ChaosSurgeGrantedLevel"]), configured(m, "surgeHits", 0)
	v.configure(a)
	s["ChaosSurgeLimit"], s["ChaosSurgeDuration"] = v.limit, v.duration
	surgeStats(r, a, "ChaosSurge", v.level, 0)
}

func (v *surgeState) reportChaos(r *calculation.Result, groups []*damageGroup, seconds float64) {
	if v.limit <= 0 {
		return
	}
	s := r.Stats
	s["ChaosSurgesGained"], s["ChaosSurgesUsed"], s["ChaosSurgesExpired"] = v.gained, v.spent, v.expired
	s["ChaosSurgesRemaining"], s["ChaosSurgeDPS"] = float64(v.count), 0
	if v.spent > 0 && v.level == 0 {
		missing(r, "rotation.chaosSurge", "Укажите уровень «Всплеска хаоса» в предмете или в группе умений.")
	}
	if v.spent > 0 && v.hits <= 0 {
		missing(r, "surgeHits", "Укажите число исходных снарядов, которые завершили полёт в области цели.")
	}
	for _, g := range groups {
		dps := g.chaosSurgeDamage / math.Max(seconds, timeEpsilon)
		g.surgeDPS += dps
		s["ChaosSurgeDPS"] += dps
	}
}
