package engine

import (
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	flaskBloodNova = "TriggeredBloodNovaFromLifeFlaskPlayer"
	// GrantedEffectStatSetsPerLevel, набор 1070, AttackCrit клиента 27491293.
	flaskBloodNovaCrit = 8
)

func flaskBloodNovaBeltLine(r *calculation.Result, e equipment, line, source string) bool {
	if e.unverified || !compatible(e, "Belt") || trimImplicit(strings.ToLower(line)) != "trigger blood nova when you use a life flask" {
		return false
	}
	r.Modifiers.Add("FlaskBloodNovaGrant", modifier.Base, 1, source)
	return true
}

func (c *Calculator) addFlaskBloodNova(m build.Model, r *calculation.Result, g build.Gem, source string, index int) string {
	flask, err := findItem(m, m.Slots["Flask 1"])
	if err != nil || !compatible(c.parseItem(flask.Raw), "Flask 1") || !r.Modifiers.Resolve("FlaskBloodNovaGrant", nil).Known {
		diagnostic(r, "missing", source, "Для кольца крови нужны пояс со свойством срабатывания Blood Nova и флакон жизни.")
		return ""
	}
	p := clientmeta.Actions(g.ID)[0].Root.Parts
	if index != 0 {
		warn(r, source, "Показаны свойства кровавой земли. Время нахождения цели на ней и периодический урон требуют проверки.")
		return ""
	}
	if m.Config["lifeFlaskUsed"].Value != "true" || p[0].Damage[g.Level] <= 0 {
		missing(r, "lifeFlaskUsed", "Для оценки кольца крови укажите использование флакона жизни и уровень умения с доступными данными.")
		return ""
	}
	r.Stats["AverageHitOnly"] = 1
	r.Stats["FlaskBloodNovaDamagePct"] = p[0].Damage[g.Level] / 100
	r.Stats["FlaskBloodNovaCostPct"] = p[0].Value(g.Level, "support_blood_nova_%_of_current_life_consumed")
	r.Stats["FlaskBloodNovaCorruptedBloodPct"] = p[0].Value(g.Level, "inflict_%_of_damage_as_corrupted_blood_on_hit")
	r.Modifiers.Add("AreaHit", modifier.Base, 1, source)
	r.Modifiers.Add("AlwaysHit", modifier.Base, 1, source)
	addCritical(r, flaskBloodNovaCrit, source)
	warn(r, source, "Показан один удар при использовании флакона. Расчёт берёт заданное здоровье перед срабатыванием. Расход зарядов флакона, Осквернённая кровь и кровавая земля пока не включены в ротацию.")
	return "physical"
}

func finishFlaskBloodNova(m build.Model, r *calculation.Result) {
	s := r.Stats
	multiplier := s["FlaskBloodNovaDamagePct"]
	if multiplier <= 0 || s["BaseCooldown"] <= 0 || configured(m, "enemyDistance", 0) > s["SkillRadius"]/10+timeEpsilon {
		return
	}
	life := min(s["LifeUnreserved"], configured(m, "initialLife", s["LifeUnreserved"]))
	cost := life * s["FlaskBloodNovaCostPct"] / 100
	if cost <= 0 || life-cost < 1 {
		return
	}
	s["AttackDamagePct"], s["BloodNovaLifeConsumed"], s["BloodNovaHits"] = multiplier, cost, 1
	r.Modifiers.Add("DamageMin.physical", modifier.Base, cost, flaskBloodNova)
	r.Modifiers.Add("DamageMax.physical", modifier.Base, cost, flaskBloodNova)
	r.Modifiers.Add("Damage.attack", modifier.More, multiplier-100, flaskBloodNova)
	r.Modifiers.Add("Seconds", modifier.Base, s["BaseCooldown"], flaskBloodNova)
}
