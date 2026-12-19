package engine

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

var qualityLabels = map[string]string{
	"active_skill_reload_speed_+%_final":      "Множитель скорости зарядки болтов, %",
	"base_skill_buff_recoup_speed_%_to_apply": "Скорость возврата ресурсов, %",
	"base_cooldown_speed_+%":                  "Скорость перезарядки, %",
	"base_cast_speed_+%":                      "Скорость сотворения чар, %",
	"attack_speed_+%":                         "Скорость атаки, %",
	"base_projectile_speed_+%":                "Скорость снарядов, %",
	"active_skill_cast_speed_+%_final":        "Множитель скорости сотворения чар, %",
	"active_skill_area_of_effect_+%_final":    "Множитель области действия, %",
	"active_skill_base_area_of_effect_radius": "Радиус в единицах клиента",
	"base_number_of_projectiles":              "Дополнительные снаряды",
	"base_skill_effect_duration":              "Длительность эффекта, мс",
	"base_reservation_efficiency_+%":          "Эффективность резервирования, %",
	"active_skill_minion_damage_+%_final":     "Множитель урона приспешников, %",
	"active_skill_minion_life_+%_final":       "Множитель здоровья приспешников, %",
	"number_of_chains":                        "Дополнительные цепи",
	"skill_effect_duration_+%":                "Длительность эффекта, %",
	"curse_effect_+%":                         "Эффект проклятия, %",
	"energy_generated_+%":                     "Получение энергии, %",
}

// Показываем исходные свойства камня отдельно от итогов ротации.
func gemPreview(g gem, level, quality int) []row {
	var lines []row
	if next := g.Damage[level+1]; len(next) == 3 {
		lines = append(lines, row{"text": fmt.Sprintf("Уровень %d · %s %v–%v", level+1, damageLabel(next[0]), next[1], next[2]), "size": 14})
	}
	if quality <= 0 {
		return lines
	}
	lines = append(lines, row{"text": fmt.Sprintf("Качество %d%% · данные клиента", quality), "size": 14})
	actions := clientmeta.Actions(g.ID)
	if len(actions) != 1 {
		return lines
	}
	q := actions[0].Root.Quality
	for _, key := range slices.Sorted(maps.Keys(q)) {
		if key == "dummy_stat_display_nothing" || q[key] == 0 {
			continue
		}
		label := qualityLabels[key]
		if label == "" {
			label = key
		}
		lines = append(lines, row{"text": fmt.Sprintf("%s %+g", label, float64(quality)*q[key]/1000), "size": 14})
	}
	return lines
}
