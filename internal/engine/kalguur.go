package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"math"
)

func kalguurSkill(group build.Group) (clientmeta.Part, bool) {
	if !group.Enabled || len(group.Gems) == 0 || !group.Gems[0].Enabled {
		return clientmeta.Part{}, false
	}
	chains := clientmeta.Actions(group.Gems[0].ID)
	if len(chains) != 1 || len(chains[0].Root.Parts) == 0 {
		return clientmeta.Part{}, false
	}
	p := chains[0].Root.Parts[0]
	return p, p.Has("skill_is_infilitrator_stolen_kalguuran_skill")
}

// Свободный резерв относится к одному выбранному умению кузницы.
func chosenKalguur(m build.Model, r *calculation.Result) int {
	cost := r.Modifiers.Resolve("KalguurEfficiency", nil).Increased
	if cost <= 0 {
		return -1
	}
	chosen := -1
	var skill clientmeta.Part
	for i, g := range m.Groups {
		p, ok := kalguurSkill(g)
		if !ok {
			continue
		}
		if chosen >= 0 {
			warn(r, "tree.kalguur", "Включено несколько умений кузницы. Оставьте одно для применения свободного резерва.")
			return -1
		}
		chosen, skill = i, p
	}
	if chosen < 0 {
		return -1
	}
	r.Stats["KalguurFreeGroup"] = float64(chosen + 1)
	r.Stats["WardCostFactor"] = 100 / (100 + cost)
	if skill.ID == "AscendancyMetaRemnantsOfKalguurPlayer" {
		remnantSources(m, r, skill)
	} else if skill.ID != "AscendancyFragmentsOfThePastPlayer" {
		warn(r, "tree.kalguur", "Убран резерв выбранного умения кузницы. Для его активных эффектов пока нет полного расчёта.")
	}
	return chosen
}

func remnantSources(m build.Model, r *calculation.Result, p clientmeta.Part) {
	s := r.Stats
	s["WardRemnantDuration"] = p.Stats["base_remnant_duration_ms"] / 1000
	s["WardRemnantOnKillPct"] = p.Stats["ward_remnants_chance_to_spawn_orb_on_killing_enemy_%"]
	s["WardRemnantOnImmobilisePct"] = p.Stats["ward_remnants_chance_to_spawn_remnant_on_immobilise_%"]
	s["WardRemnantCooldown"] = p.Stats["ward_remnants_spawn_remnant_on_immobilise_cooldown_ms"] / 1000
	kills := math.Floor(configured(m, "rotationSeconds", 10) * configured(m, "trapKillsPerSecond", 0))
	s["ExpectedWardRemnantsOnKill"] = kills * s["WardRemnantOnKillPct"] / 100
	assumption(r, "tree.kalguur", "Реликты Калгуура не резервируют дух. Рассчитано ожидаемое число сгустков от убийств. Подбор и переполнение барьера не моделируются.")
}
