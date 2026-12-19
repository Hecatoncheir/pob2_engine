package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Запас свирепости, метка и усиление виверны общие у групп.
// Удар и его повторы пользуются одной оплатой.
type formState struct {
	current string
	marked  bool
	marks   remainder
}
type formSeries struct {
	animal                          string
	hits                            float64
	shifted, enhanced, powerChance  float64
	charged                         bool
	saved, awards, contacts, landed remainder
}

func animal(id string) string {
	for _, tag := range []string{"Bear", "Wolf", "Wyvern"} {
		if clientmeta.HasTag(id, tag) {
			return tag
		}
	}
	return ""
}

func (g *damageGroup) prepareForm(m build.Model, r *calculation.Result) {
	a := g.series
	v := &formSeries{hits: 1}
	a.form = v
	s := g.damage.Stats
	v.animal = animal(g.id)
	const source = "attack.form"
	switch a.id {
	case "BearMaulPlayer":
		assumption(r, source, "Свирепость накапливается по ожидаемому числу попаданий с общим интервалом получения. Естественная потеря при паузах не учитывается.")
	case moltenCrashAction:
		warn(r, source, "Учтено одно попадание приземления. Второй удар, зависимость времени от расстояния, расселины и расход свирепости не рассчитаны.")
	case "FuriousSlamPlayer":
		v.hits = min(2, max(1, g.damage.Target.HitsPerUse))
		assumption(r, source, "При достаточной свирепости применён усиленный вариант. По умолчанию цель пересекает одну волну. Можно задать два попадания за применение.")
	case "LunarAssaultPlayer":
		s["FreezeMultiplier"] = 1 + s["ColdHitFreezePct"]/100
	case "WolfCrossSlashPlayer":
		a.follow = &followup{normal: g.areaFollowup(a.other), delay: a.part.Stats["wolf_pounce_mark_shockwave_delay_ms"] / 1000}
		assumption(r, source, "Цель находится на пересечении двух ударов. Вероятность активации метки учитывает оба попадания. Без внешнего источника осколков льда их взрыв не добавляется.")
	case "WingBlastPlayer":
		a.unique = a.unique || opponentKind(m.Config["enemyProfile"].Value) == "unique"
		s["CannotStun"] = 1
		assumption(r, source, "Готовность к оглушению задана на каждое применение. Волна возникает только при попадании по готовой цели и сама не даёт второй заряд.")
	case "RollingMagmaPlayer":
		chains := g.damage.Mods.Resolve("ChainCount", nil).Apply(s["MagmaChains"]+s["AdditionalChains"], modifier.Floor)
		s["MagmaMaxImpacts"] = 1 + max(0, chains)
		v.hits = min(s["MagmaMaxImpacts"], max(1, g.damage.Target.HitsPerUse))
		assumption(r, source, "Число попаданий по цели ограничено первым ударом и отскоками. Выбраны последовательные попадания с первого, без времени полёта и активации трещин.")
	case "WyvernRendPlayer":
		s["RendDurationMS"] = g.damage.Mods.Resolve("SkillDuration", nil).Apply(s["RendDurationMS"], modifier.Exact)
		assumption(r, source, "Заряд энергии тратится в начале атаки, если усиление ещё не действует. Скорость и вариант удара выбираются в момент начала.")
	}
	g.damage.Target.HitsPerUse = 1
}

func (f *fight) canEmpowerRend(g *damageGroup) bool {
	return f.gains.rend.at(f.now) > 0 || f.charges.pools[power].current >= 1 && g.bonus("NoChargeSpend") == 0 && g.damage.Stats["RendDurationMS"] > 0
}

func (f *fight) formTime(g *damageGroup, cast float64) float64 {
	a := g.series
	if a == nil || a.form == nil {
		return cast
	}
	if a.form.animal != f.forms.current {
		cast += a.part.Stats["use_time_+_ms_if_shapeshift_required"] / 1000
	}
	if a.id == "WyvernRendPlayer" && f.canEmpowerRend(g) {
		cast /= max(.01, 1+a.other.Stats["supplementary_stat_container_attack_speed_+%_final"]/100)
	}
	return cast
}

func (f *fight) beginForm(g *damageGroup) {
	w := &f.forms
	a := g.series
	if a == nil || a.form == nil {
		w.current = animal(g.id)
		return
	}
	v := a.form
	if v.animal != w.current {
		v.shifted++
		w.current = v.animal
	}
	f.payForm(g)
}

func (f *fight) payForm(g *damageGroup) {
	a := g.series
	v := a.form
	switch a.id {
	case "FuriousSlamPlayer":
		cost := a.part.Stats["bear_slam_spend_X_rage_for_stronger_slam"]
		v.charged = cost > 0 && f.rage.current >= cost
		if v.charged && v.saved.take(g.bonus("SaveRagePct")/100) == 0 {
			f.rage.spend(cost)
		}
	case "WyvernRendPlayer":
		s := g.damage.Stats
		v.charged = f.canEmpowerRend(g)
		if v.charged && f.gains.rend.at(f.now) == 0 && f.charges.consume(g, power, 1) > 0 {
			ms := s["RendDurationMS"]
			f.gains.rend.start(f.now, f.seconds, ms, s["RendLightningPct"])
			// На самой границе боя удар ещё может попасть под усиление.
			f.gains.rend.end = f.now + ms/1000
		}
	}
}

func (f *fight) formStrike(g *damageGroup, factor float64) {
	a := g.series
	v := a.form
	if v.charged {
		factor *= a.ratio
		v.enhanced++
	}
	switch a.id {
	case "WolfCrossSlashPlayer":
		f.crossSlash(g, factor)
	case "WingBlastPlayer":
		f.wingBlast(g, factor)
	default:
		f.strikeOnce(g, factor)
		// Дробное среднее число попаданий накапливаем между применениями.
		hits := int(v.contacts.take(v.hits))
		for i := 1; i < hits; i++ {
			f.extraStrike(g, factor*(1+float64(i)*g.damage.Stats["MagmaMorePerChain"]/100))
			a.secondaryHits++
		}
		if a.id == "FuriousSlamPlayer" && v.charged {
			f.slamGround(g)
		}
	}
}

func (f *fight) slamGround(g *damageGroup) {
	if g.ground == nil {
		return
	}
	ms := g.series.other.Stats["base_skill_effect_duration"]
	duration := g.groundDuration()
	g.ground.slams++
	f.ground.place(f.now, f.seconds, duration.Apply(ms, modifier.Exact), g.ground)
}

func (f *fight) wingBlast(g *damageGroup, factor float64) {
	a := g.series
	f.strikeOnce(g, factor)
	chance := min(1, g.damage.ExpectedHits())
	if !a.primed || a.form.landed.take(chance) == 0 {
		return
	}
	f.heavyStun(g)
	v := a.form
	award := g.damage.Stats["WingChargeChance"] / 100
	v.powerChance += award
	f.charges.grant(f.now, g, power, v.awards.take(award))
	if a.unique {
		factor *= 1 + a.other.Stats["wing_blast_shockwave_damage_+%_final_if_created_from_unique"]/100
	}
	f.extraStrike(g, factor*a.ratio)
	a.secondaryHits++
}

func (f *fight) crossSlash(g *damageGroup, factor float64) {
	a := g.series
	f.strikeOnce(g, factor)
	f.strikeOnce(g, factor)
	a.secondaryHits++
	mark := &f.frost.mark
	if !f.forms.marked && !mark.active(f.now) {
		return
	}
	chance := math.Pow(min(1, g.damage.ExpectedHits()), 2)
	// Неполное попадание не снимает метку. Как и для зарядов,
	// дробная вероятность сохраняется до целого события.
	if f.forms.marks.take(chance) == 0 {
		return
	}
	f.forms.marked = false
	mark.consume(f.now)
	f.chargedGround(f.now)
	f.scheduleAttack(g, factor)
}

func (v *formSeries) report(s map[string]float64, prefix string) {
	s[prefix+"FormChanges"] = v.shifted
	s[prefix+"EnhancedStrikes"] = v.enhanced
	s[prefix+"ExpectedWingCharges"] = v.powerChance
}
