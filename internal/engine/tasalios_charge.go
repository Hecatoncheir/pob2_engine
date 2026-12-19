package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	tasalioChargeAction = "TasaliosChargePlayer"
	tasalioImplosion    = "TasaliosChargePlayerImplosion"
	tasalioExplosion    = "TasaliosChargePlayerExplosion"
	riptideBase         = "Metadata/Items/Weapons/OneHandWeapons/OneHandSpears/FourSpear10"
)

func (c *Calculator) addTasalioAttack(m build.Model, r *calculation.Result, g build.Gem, source string, attacks []clientmeta.Attack, index int) string {
	main, off := c.held(m, "Weapon 1"), c.held(m, "Weapon 2")
	if !main.isNamedUnique(riptideBase, "Riptide", "Быстрина") {
		diagnostic(r, "missing", source, "«Раж Тасалио» дарует уникальное копьё «Быстрина» в активном наборе.")
		return ""
	}
	if index >= len(attacks) {
		warn(r, source, "Не найдена выбранная часть «Ража Тасалио».")
		return ""
	}
	a, part := tasalioChargeStats(r, g, source), attacks[index]
	if part.Effect != tasalioChargeAction {
		r.Stats["QualityRadius"] = a.QualityBonus(g.Quality, "active_skill_base_area_of_effect_radius")
	}
	if part.Effect == tasalioImplosion {
		assumption(r, source, "Притяжение следует за попаданием по замороженной цели. Показаны параметры области и интервала стягивания.")
		return ""
	}
	if part.Damage[g.Level] <= 0 {
		warn(r, source, "Для выбранной части «Ража Тасалио» нет данных этого уровня.")
		return ""
	}
	if !prepareTasalioPart(m, r, g, a, part.Effect, source) {
		return ""
	}
	return armedHit(m, r, source, g, part, index, main, off)
}

func tasalioChargeStats(r *calculation.Result, g build.Gem, source string) clientmeta.Action {
	a := clientmeta.Actions(g.ID)[0].Root
	pull, blast := a.Parts[1], a.Parts[2]
	const radius = "active_skill_base_area_of_effect_radius"
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["TasalioPullRadius"] = pull.Stats[radius] + a.QualityBonus(g.Quality, radius)
	s["TasalioBlastRadius"] = blast.Stats[radius] + a.QualityBonus(g.Quality, radius)
	s["TasalioPullIntervalSeconds"] = pull.Stats["riptide_pull_interval_ms"] / 1000
	s["TasalioExplosionDamagePct"] = blast.Damage[g.Level] / 100
	s["TasalioExplosionMorePerEnemyPower"] = blast.Stats["skill_riptide_explosion_damage_+%_final_per_target_monster_power"]
	s["TasalioDrenchSeconds"] = blast.Stats["skill_base_drench_on_hit_duration_ms"] / 1000
	r.Modifiers.Add("CannotFreeze", modifier.Base, 1, source)
	warn(r, source, "Выпад и взрыв оценены по отдельности. Притяжение, поглощение заморозки, задержка взрыва и промокание в ротации пока не рассчитаны.")
	return a
}

func prepareTasalioPart(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, effect, source string) bool {
	if effect == tasalioChargeAction {
		r.Modifiers.Add("Damage", modifier.More, dashDamage(m, r, a, a.Parts[0], g, source), source)
		return true
	}
	if m.Config["enemyFrozen"].Value != "true" {
		missing(r, "enemyFrozen", "Для оценки взрыва «Ража Тасалио» укажите заморозку цели к моменту попадания выпада.")
		return false
	}
	more := max(0, configured(m, "enemyPower", 1)) * r.Stats["TasalioExplosionMorePerEnemyPower"]
	r.Modifiers.Add("Damage", modifier.More, more, source)
	assumption(r, source, "Оценён один взрыв по цели после попадания выпада. Урон и дальность выпада в расчёт взрыва не входят.")
	return true
}
