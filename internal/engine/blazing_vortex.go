package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const blazingVortexID = "Metadata/Items/Gem/SkillGemBlazingVortex"
const tornadoShotID = "Metadata/Items/Gem/SkillGemTornadoShot"

func projectileVortexElement(id string) string {
	switch id {
	case blazingVortexID:
		return "Fire"
	case tornadoShotID:
		return "Physical"
	}
	return ""
}

func (c *Calculator) prepareProjectileVortex(m build.Model, r *calculation.Result, g build.Gem, source string) bool {
	element := projectileVortexElement(g.ID)
	if element == "" {
		return false
	}
	assumption(r, source+".path", "На линии полёта по умолчанию один вихрь. Из каждого кольца дальше по этой линии летит одна копия. Остальные снаряды расходятся в стороны и не бьют ту же цель.")
	main, off := c.held(m, "Weapon 1"), c.held(m, "Weapon 2")
	if !attackEquipment(m, main, off, "bow", g.ID) {
		reportAttackWeapon(r, source, "bow", main, off)
		return true
	}
	if main.weapon.Speed <= 0 {
		warn(r, source, "Неизвестна скорость лука для применения вихря.")
		return true
	}
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) < 2 {
		return true
	}
	a := chains[0].Root
	p := a.Parts[1]
	t := a.Timing(g.Level)
	limitKey := "base_number_of_tornado_shots_allowed"
	r.Stats["VortexLimit"] = math.Floor(a.Parts[0].Value(g.Level, limitKey) + a.QualityBonus(g.Quality, limitKey))
	r.Stats["VortexHitLimit"] = a.Parts[0].Value(g.Level, "tornado_shot_number_of_hits_allowed")
	r.Stats["VortexFlightSeconds"] = configured(m, "projectileFlightSeconds", 0)
	r.Stats["VortexVolley"] = 1 + a.Parts[0].Value(g.Level, "number_of_additional_projectiles")
	r.Stats["VortexCopyRange"] = p.Value(g.Level, "tornado_shot_projectile_range") / 10
	r.Stats["VortexDamageRadius"] = a.Parts[0].Value(g.Level, "active_skill_base_secondary_area_of_effect_radius") / 10
	r.Stats["VortexRingSize"] = p.Value(g.Level, "base_number_of_projectiles")
	const damage = "tornado_shot_projectile_damage_+%_final"
	r.Stats["VortexCopiedDamagePct"] = p.Value(g.Level, damage) + a.QualityBonus(g.Quality, damage)
	cd := a.Parts[0].Value(g.Level, "active_skill_fire_tornado_cooldown_ms") / 1000
	r.Stats["VortexContactCooldown"] = cd
	r.Stats["VortexProjectilesPerSecond"] = configured(m, "vortexProjectilesPerSecond", 0)
	r.Stats["RiteLevel"] = float64(g.Level)
	r.Stats["BaseDotDPS"] = p.Value(g.Level, "base_"+strings.ToLower(element)+"_damage_to_deal_per_minute") / 60
	r.Stats["BaseDuration"] = (p.Value(g.Level, "base_skill_effect_duration") + r.Modifiers.Resolve("DurationMs", nil).Base) / 1000
	r.Modifiers.Add("Seconds", modifier.Base, 1/main.weapon.Speed+t.Added, source)
	r.Modifiers.Add("Speed.attack", modifier.More, t.Speed, source)
	addCastTime(r, g.ID, source)
	assumption(r, source, "Расстояние до цели задано от первого вихря залпа. Остальные стоят на пути снаряда за пределами цели. Вихри появляются после полёта. Подходящие невозвращающиеся снаряды попадают в него равномерно с заданной частотой, первый — через один интервал. Однотипный постепенный урон не складывается.")
	return true
}
