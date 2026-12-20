package engine

import (
	"fmt"
	"maps"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

var qualityLabels = map[string]string{
	"active_skill_reload_speed_+%_final":               "Множитель скорости зарядки болтов, %",
	"base_skill_buff_recoup_speed_%_to_apply":          "Скорость возврата ресурсов, %",
	"base_cooldown_speed_+%":                           "Скорость перезарядки, %",
	"base_cast_speed_+%":                               "Скорость сотворения чар, %",
	"attack_speed_+%":                                  "Скорость атаки, %",
	"base_projectile_speed_+%":                         "Скорость снарядов, %",
	"active_skill_cast_speed_+%_final":                 "Множитель скорости сотворения чар, %",
	"active_skill_area_of_effect_+%_final":             "Множитель области действия, %",
	"active_skill_base_area_of_effect_radius":          "Радиус в единицах клиента",
	"base_number_of_projectiles":                       "Дополнительные снаряды",
	"base_totem_duration":                              "Время жизни тотема, мс",
	"base_secondary_skill_effect_duration":             "Длительность второго эффекта, мс",
	"base_skill_area_of_effect_+%":                     "Увеличение площади действия, %",
	"active_skill_ignite_effect_+%_final":              "Множитель силы поджога, %",
	"active_skill_fire_damage_+%_final":                "Множитель урона огнём, %",
	"bone_offering_after_shield_loss_buff_duration_ms": "Защита после разрушения щита, мс",
	"base_skill_effect_duration":                       "Длительность эффекта, мс",
	"base_reservation_efficiency_+%":                   "Эффективность резервирования, %",
	"active_skill_minion_damage_+%_final":              "Множитель урона приспешников, %",
	"active_skill_minion_life_+%_final":                "Множитель здоровья приспешников, %",
	"number_of_chains":                                 "Дополнительные цепи",
	"skill_effect_duration_+%":                         "Длительность эффекта, %",
	"curse_effect_+%":                                  "Эффект проклятия, %",
	"energy_generated_+%":                              "Получение энергии, %",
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
	lines = previewQuality(lines, actions[0].Root, quality, "")
	for i, a := range actions[0].Linked {
		lines = previewQuality(lines, a, quality, fmt.Sprintf("Связанное действие %d · ", i+1))
	}
	return lines
}

func previewQuality(lines []row, a clientmeta.Action, quality int, prefix string) []row {
	q := a.Quality
	for _, key := range slices.Sorted(maps.Keys(q)) {
		if !qualityStat(key, q[key]) {
			continue
		}
		label := qualityLabels[key]
		if label == "" {
			label = key
		}
		lines = append(lines, row{"text": fmt.Sprintf("%s%s %+g", prefix, label, a.QualityBonus(quality, key)), "size": 14})
	}
	return lines
}
