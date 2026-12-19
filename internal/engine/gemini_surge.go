package engine

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const (
	geminiSurgeGem = "Metadata/Items/Gem/SkillGemGeminiSurge"
	dyadCrossbow   = "Metadata/Items/Weapons/TwoHandWeapons/Crossbows/FourCrossbow5"
)

var geminiGrant = regexp.MustCompile(`^(?:Grants Skill: Level ([0-9]+) Gemini Surge|Дарует умение: Всплеск Близнецов ([0-9]+)-го уровня)$`)
var geminiRollPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)gain ([0-9]+) Cold Surges? or ([0-9]+) Fire Surges?`),
	regexp.MustCompile(`(?i)получить либо ([0-9]+) Всплеск(?:а|ов)? холода либо ([0-9]+) Всплеск(?:а|ов)? огня`),
}

func geminiRoll(w equipment) [2]float64 {
	var text strings.Builder
	for _, row := range w.lines {
		text.WriteString(trimImplicit(row["text"].(string)))
		text.WriteByte(' ')
	}
	for _, pattern := range geminiRollPatterns {
		if match := pattern.FindStringSubmatch(text.String()); match != nil {
			cold, _ := strconv.Atoi(match[1])
			fire, _ := strconv.Atoi(match[2])
			return [2]float64{float64(cold), float64(fire)}
		}
	}
	return [2]float64{}
}

func (c *Calculator) prepareGeminiSurge(m build.Model, r *calculation.Result) {
	w := c.held(m, "Weapon 1")
	if !w.isNamedUnique(dyadCrossbow, "Double Vision", "Двойное видение") {
		return
	}
	group := grantedGroup(m, geminiSurgeGem)
	level := itemGrantLevel(w, geminiGrant)
	if level == 0 && group > 0 {
		level = m.Groups[group-1].Gems[0].Level
	}
	roll := geminiRoll(w)
	r.Stats["GeminiSurgeWeapon"] = 1
	r.Stats["GeminiSurgeGrantedLevel"] = float64(level)
	r.Stats["GeminiColdSurgesPerReload"], r.Stats["GeminiFireSurgesPerReload"] = roll[0], roll[1]
	r.Granted = append(r.Granted, calculation.GrantedSkill{ID: geminiSurgeGem, Name: "Всплеск Близнецов", Group: group})
}

func describeGeminiSurge(r *calculation.Result, g build.Gem, source string) {
	surgeStats(r, clientmeta.Actions(g.ID)[0].Root, "GeminiSurge", g.Level, g.Quality)
	warn(r, source, "«Всплеск Близнецов» дарует самострел «Двойное видение». Рассчитана обычная перезарядка и один снаряд за применение. Иные способы зарядки, камни поддержки всплеска и траектории снарядов требуют проверки.")
}

type geminiSurge struct {
	pools  [2]surgeState
	roll   [2]float64
	next   int
	blasts float64
}

func (g *geminiSurge) setup(m build.Model, r *calculation.Result) {
	s := r.Stats
	if s["GeminiSurgeWeapon"] == 0 {
		return
	}
	a := clientmeta.Actions(geminiSurgeGem)[0].Root
	level, quality := int(s["GeminiSurgeGrantedLevel"]), 0
	if index := grantedGroup(m, geminiSurgeGem); index > 0 {
		quality = m.Groups[index-1].Gems[0].Quality
	}
	g.roll = [2]float64{s["GeminiColdSurgesPerReload"], s["GeminiFireSurgesPerReload"]}
	hitLimit := a.Parts[0].Value(level, "surge_can_apply_to_X_number_of_projectiles_per_skill_use")
	for i := range g.pools {
		p := &g.pools[i]
		p.level, p.hits = level, min(hitLimit, configured(m, "surgeHits", 0))
		p.configure(a)
	}
	s["GeminiSurgeLimit"], s["GeminiSurgeDuration"] = g.pools[0].limit, g.pools[0].duration
	s["GeminiSurgeProjectileLimit"] = hitLimit
	surgeStats(r, a, "GeminiSurge", level, quality)
}

func (g *geminiSurge) reload(at float64) {
	if g.pools[0].limit <= 0 {
		return
	}
	g.pools[g.next].gain(at, g.roll[g.next])
	g.next = 1 - g.next
}

func (g *geminiSurge) use(attack *damageGroup, at float64) [2]bool {
	if attack.damage.Stats["BoltCount"] <= 0 {
		return [2]bool{}
	}
	return [2]bool{g.pools[0].use(attack, at), g.pools[1].use(attack, at)}
}

func (g *geminiSurge) blast(attack *damageGroup, used [2]bool) {
	for i, effect := range [2]string{"GeminiSurgeColdPlayer", "GeminiSurgeFirePlayer"} {
		if used[i] {
			g.blasts += g.pools[i].hits
			attack.geminiSurgeDamage += g.pools[i].blastDamage(attack, geminiSurgeGem, effect)
		}
	}
}

func (g *geminiSurge) report(r *calculation.Result, groups []*damageGroup, seconds float64) {
	if g.pools[0].limit <= 0 {
		return
	}
	for i, element := range [2]string{"Cold", "Fire"} {
		p := &g.pools[i]
		p.expire(seconds)
		prefix := "Gemini" + element + "Surges"
		r.Stats[prefix+"Gained"], r.Stats[prefix+"Used"] = p.gained, p.spent
		r.Stats[prefix+"Remaining"], r.Stats[prefix+"Expired"] = float64(p.count), p.expired
	}
	r.Stats["GeminiSurgeDPS"] = 0
	r.Stats["GeminiSurgeBlastsAtTarget"] = g.blasts
	for _, attack := range groups {
		dps := attack.geminiSurgeDamage / math.Max(seconds, timeEpsilon)
		attack.surgeDPS += dps
		r.Stats["GeminiSurgeDPS"] += dps
	}
	g.warn(r)
}

func (g *geminiSurge) warn(r *calculation.Result) {
	if g.roll[0] <= 0 || g.roll[1] <= 0 {
		missing(r, "rotation.gemini", "Укажите свойства «Двойного видения» с числом всплесков холода и огня при перезарядке.")
	}
	if g.pools[0].level <= 0 {
		missing(r, "rotation.gemini", "Укажите уровень «Всплеска Близнецов» в предмете или в группе.")
	}
	if g.pools[0].spent+g.pools[1].spent > 0 && g.pools[0].hits <= 0 {
		missing(r, "surgeHits", "Укажите число исходных снарядов, которые завершили полёт в области цели.")
	}
	assumption(r, "rotation.gemini", "Первая обычная перезарядка считается источником холода, следующая — огня. При наличии обоих запасов каждый расходуется отдельно.")
}
