package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Для вспомогательной Завесы показываем результат одного входа в скрытность.
// Он не означает, что персонаж автоматически расходует все трупы в начале боя.
func shroudEvent(m build.Model, r *calculation.Result, c clientmeta.Chain, level int, source string) bool {
	p := c.Root.Parts[0]
	v := func(k string) float64 { return p.Value(level, k) }
	s := r.Stats
	switch c.Root.ID {
	case "SupportDeatheaterPlayer":
		n := min(configured(m, "nearbyCorpses", 0), v("support_deatheater_consume_up_to_X_corpses_on_entering_stealth"))
		s["ShroudCorpseRadius"] = v("support_deatheater_corpse_search_radius") / 10
		s["ShroudCorpsesConsumed"] = n
		for _, pool := range []string{"Life", "Mana"} {
			key := map[string]string{"Life": "life", "Mana": "mana"}[pool]
			s["Shroud"+pool+"Recovery"] = n * s[pool] * v("support_deatheater_recover_%_maximum_"+key+"_per_corpse") / 100
		}
		assumption(r, source, "Показано возможное восстановление за один вход в скрытность по числу трупов рядом, до ограничения свободным запасом.")
	case "SupportBeguilingShadesPlayer":
		s["ShroudDetectionImmunity"] = v("support_sacrificial_shades_detection_immunity_ms") / 1000
		s["ShroudMaxDetectionDelay"] = configured(m, "shadesAtDetection", 0) * s["ShroudDetectionImmunity"]
		assumption(r, source, "Каждая доступная тень жертвуется при следующей попытке обнаружения после окончания предыдущей защиты.")
	default:
		return false
	}
	return true
}
