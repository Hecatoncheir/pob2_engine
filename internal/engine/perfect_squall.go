package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	perfectSquallAction = "PerfectSquallPlayer"
	perfectSquallLarge  = "PerfectSquallLargePlayer"
	perfectSquallSmall  = "PerfectSquallSmallPlayer"
	windripperBase      = "Metadata/Items/Weapons/TwoHandWeapons/Bows/FourBow12"
)

func (c *Calculator) addPerfectSquall(m build.Model, r *calculation.Result, g build.Gem, source string, attacks []clientmeta.Attack, index int) string {
	main, off := c.held(m, "Weapon 1"), c.held(m, "Weapon 2")
	if !main.isNamedUnique(windripperBase, "Windripper", "Рассекатель ветра") {
		diagnostic(r, "missing", source, "«Идеальный шквал» дарует уникальный лук «Рассекатель ветра» в активном наборе.")
		return ""
	}
	if len(attacks) != 3 || index >= len(attacks) {
		warn(r, source, "Не найдены три части «Идеального шквала».")
		return ""
	}
	a := clientmeta.Actions(g.ID)[0].Root
	prepareTimedWindow(m, r, g, a, source)
	if index == 0 && r.Stats["PerfectRelease"] > 0 {
		index = 1
	}
	if index > 0 && r.Stats["PerfectRelease"] == 0 {
		missing(r, "perfectTiming", "Для расчёта шквала укажите идеальный выпуск.")
		return ""
	}
	part := attacks[index]
	if part.Damage[g.Level] <= 0 {
		warn(r, source, "Для выбранной части «Идеального шквала» нет данных этого уровня.")
		return ""
	}
	squallHitStats(r, g, a, index, source)
	if index > 0 {
		squallElement(m, r, source)
	}
	return armedHit(m, r, source, g, part, index, main, off)
}

func squallHitStats(r *calculation.Result, g build.Gem, a clientmeta.Action, index int, source string) {
	p := a.Parts[index]
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["SquallSmallProjectiles"] = a.Parts[2].Value(g.Level, "base_number_of_projectiles")
	if index > 0 {
		s["BaseSkillRadius"] = p.Value(g.Level, "active_skill_base_area_of_effect_radius")
		s["GemEffectSeconds"] = p.Value(g.Level, "base_skill_effect_duration") / 1000
		s["SquallHitIntervalSeconds"] = p.Value(g.Level, "twister_hit_interval_ms") / 1000
		s["SquallElementalGainPct"] = p.Value(g.Level, "twister_gain_%_elemental_damage_of_corresponding_type")
		slow := p.Value(g.Level, "active_skill_projectile_speed_+%_final")
		s["SquallProjectileSpeedMorePct"] = slow
		r.Modifiers.Add("ProjectileSpeed", modifier.More, slow, source)
		r.Modifiers.Add("BlindChance", modifier.Base, p.Value(g.Level, "attacks_chance_to_blind_on_hit_%"), source)
	}
	warn(r, source, "Показано одно попадание выбранного снаряда. Повторные попадания шквалов, образование новых шквалов и длительность цикла требуют проверки.")
}

func squallElement(m build.Model, r *calculation.Result, source string) {
	if name := selectedGroundElement(m, "squallElement"); name != "" {
		r.Modifiers.Add("Gain"+name, modifier.Base, r.Stats["SquallElementalGainPct"], source+".element")
		assumption(r, source+".element", "Стихия шквала задана после пересечения со стихийной землёй или поглощения стихийного вихря. Само пересечение в ротации не моделируется.")
	}
}
