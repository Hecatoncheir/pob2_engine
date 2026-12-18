package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func bastionLight(m build.Model, r *calculation.Result, value func(string) float64, duration float64, source string) {
	buildup := value("base_bastion_of_light_buildup_permyriad_per_second")
	if buildup <= 0 || duration <= 0 {
		warn(r, source, "В таблице этого уровня нет времени накопления или длительности Бастиона света.")
		return
	}
	start := 10000 / buildup
	elapsed := configured(m, "bastionSecondsSinceStopped", 0)
	s := r.Stats
	s["BastionChargeSeconds"], s["BastionDuration"] = start, duration
	s["BastionGroundRadiusMetres"] = value("bastion_of_light_consecrated_ground_radius") / 10
	s["BastionLifeRegenPerSecond"] = value("base_skill_buff_life_regeneration_rate_per_minute_to_apply") / 60
	s["BastionMovementSpeedPct"] = value("base_skill_buff_movement_speed_+%_to_apply")
	assumption(r, source, "Момент задаётся от остановки персонажа. Расчёт использует состояние первого усиления в этот момент. Повторное накопление и перемещение по освящённой земле не моделируются.")
	if elapsed+timeEpsilon < start || elapsed+timeEpsilon >= start+duration {
		return
	}
	s["BastionActive"] = 1
	r.Modifiers.Add("LifeRegenRate", modifier.Base, s["BastionLifeRegenPerSecond"], source)
	r.Modifiers.Add("MovementSpeed", modifier.Increase, s["BastionMovementSpeedPct"], source)
	for _, name := range []string{"Freeze", "Chill", "Ignite", "Shock", "Electrocute", "LightStun"} {
		r.Modifiers.Add(name+"Immune", modifier.Base, 1, source)
	}
}
