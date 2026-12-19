package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	tearRealityDash = "TearThroughRealityPlayer"
	benevolenceBase = "Metadata/Items/Weapons/OneHandWeapons/OneHandSwords/FourOneHandSword12"
)

func (c *Calculator) addTearThroughReality(m build.Model, r *calculation.Result, g build.Gem, source string, attacks []clientmeta.Attack, index int) string {
	main, off := c.held(m, "Weapon 1"), c.held(m, "Weapon 2")
	if !main.isNamedUnique(benevolenceBase, "Benevolence", "Благослонность") {
		diagnostic(r, "missing", source, "«Прорыв сквозь реальность» дарует уникальный меч «Благослонность» в активном наборе.")
		return ""
	}
	if index >= len(attacks) {
		warn(r, source, "Не найдена выбранная часть «Прорыва сквозь реальность».")
		return ""
	}
	a := clientmeta.Actions(g.ID)[0].Root
	dash := tearRealityStats(r, g, a)
	if index == 1 {
		warn(r, source, "Разрыв создаётся из стойки готовности и поджигает без попадания. Показаны его параметры, период наложения и сам поджог пока не рассчитаны.")
		return ""
	}
	if attacks[index].Damage[g.Level] <= 0 {
		warn(r, source, "Для рывка «Прорыва сквозь реальность» нет данных этого уровня.")
		return ""
	}
	r.Modifiers.Add("GainFire", modifier.Base, dash.Value(g.Level, "active_skill_base_all_damage_%_to_gain_as_fire"), source)
	warn(r, source, "Показан один удар по цели на пути рывка. Геометрия траектории, свойства «Воплощения хаоса» и переход к разрыву в стойке готовности требуют проверки.")
	return armedHit(m, r, source, g, attacks[index], index, main, off)
}

func tearRealityStats(r *calculation.Result, g build.Gem, a clientmeta.Action) clientmeta.Part {
	dash, tear := a.Parts[0], a.Parts[1]
	const radius = "active_skill_base_area_of_effect_radius"
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["TearDashRangeMetres"] = dash.Value(g.Level, "base_melee_dash_range") / 10
	s["TearDashWidthMetres"] = dash.Value(g.Level, radius) / 10
	s["TearWidthMetres"] = 2 * tear.Value(g.Level, radius) / 10
	s["TearDurationSeconds"] = tear.Value(g.Level, "base_skill_effect_duration") / 1000
	s["TearIgniteSourceDamagePct"] = tear.Damage[g.Level] / 100
	return dash
}
