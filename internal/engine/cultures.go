package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Затраты известны после определения основного диапазона. Переносим
// ту же долю добавленного урона в стихию, выбранную атакой.
func addLifeCostDamage(r *calculation.Result) {
	if r.Stats["AttackDamagePct"] <= 0 {
		return
	}
	amount := r.Stats["LifeCost"] * r.Modifiers.Resolve("LifeCostPhysical", nil).Base / 100
	if amount <= 0 {
		return
	}
	const src = "tree.49874"
	r.Stats["LifeCostAddedPhysical"] = amount
	r.Modifiers.Add("AddedMin.physical", modifier.Base, amount, src)
	r.Modifiers.Add("AddedMax.physical", modifier.Base, amount, src)
	w := weaponStats{Min: amount, Max: amount}
	for _, part := range r.Modifiers {
		if strings.HasSuffix(part.Source, ".conversion") && strings.HasPrefix(part.Stat, "DamageMin.") {
			share := r.Stats["ConversionPct"] / 100
			addRange(r, strings.TrimPrefix(part.Stat, "DamageMin."), w, share, src)
			addRange(r, "physical", w, 1-share, src)
			return
		}
	}
	addRange(r, "physical", w, 1, src)
}

// Подсказка Wind Blades описывает хранилище из десяти клинков.
// Без данных о траектории диска не подменяем его попадания ударами героя.
func (p *rotationPlan) windBlades(m build.Model, r *calculation.Result, target native.Target) {
	if r.Stats["WindBladeOnDisk"] == 0 {
		return
	}
	damage := configured(m, "sandDiskPhysical", 0)
	count := int(configured(m, "sandDiskCount", 0))
	interval := configured(m, "sandDiskInterval", 0)
	if count == 0 && damage == 0 {
		return
	}
	if count < 1 || count > 1000 || damage <= 0 || damage > 1e9 || interval < 0 || interval > 120 {
		missing(r, "sandDiskCount", "Для ветряных клинков задайте урон песчаного диска и число попаданий в серии (1–1000).")
		return
	}
	if count > 1 && m.Config["sandDiskInterval"].Value == "" {
		missing(r, "sandDiskInterval", "Укажите интервал между попаданиями дисков. Для одновременных попаданий задайте ноль.")
		return
	}
	if hasDash(m) {
		p.fight.winds = &windSeries{damage: damage, count: count, interval: interval}
		assumption(r, "tree.37", "Рывок активирует накопленные клинки до их обычного срабатывания. Урон песчаных дисков задан в условиях.")
		return
	}
	total, hits := windBladeDamage(target, damage, count, interval, p.fight.seconds)
	r.Stats["WindBladesActivated"] = float64(hits)
	r.Stats["WindBladeDPS"] = total / p.fight.seconds
	assumption(r, "tree.37", "Попадания песчаных дисков заданы отдельной серией с начала боя. В урон ротации добавлены только сработавшие до конца боя клинки.")
}

func windBladeDamage(target native.Target, damage float64, count int, interval, seconds float64) (float64, int) {
	// Выдерживаем две секунды с последнего наложения. Удары сверх
	// лимита не накладывают клинок и не продлевают задержку.
	hit := native.SkillDamage{Target: target, Stats: map[string]float64{"PhysicalAverage": damage * .2}}
	var stored, activated int
	var due float64
	for i := range count {
		at := float64(i) * interval
		if at > seconds {
			break
		}
		if at+timeEpsilon >= due {
			activated += stored
			stored = 0
		}
		if stored < 10 {
			stored++
			due = at + 2
		}
	}
	if due <= seconds+timeEpsilon {
		activated += stored
	}
	return math.Max(0, hit.DamageOnHit()) * float64(activated), activated
}
