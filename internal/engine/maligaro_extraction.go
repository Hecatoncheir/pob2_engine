package engine

import (
	"math"
	"slices"
	"strconv"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	maligaroExtraction = "MaligarosPerfectionExtractionPlayer"
	maligaroShard      = "MaligarosPerfectionProjectilePlayer"
	grandHeistNode     = 42151
	maligaroArmEffect  = 15108
)

func (c *Calculator) addMaligaroExtraction(m build.Model, r *calculation.Result, g build.Gem, source string, attacks []clientmeta.Attack, index int) string {
	nodes, _ := activeNodes(m)
	if !slices.Contains(nodes, grandHeistNode) || m.PassiveChoices[strconv.Itoa(grandHeistNode)] != maligaroArmEffect {
		diagnostic(r, "missing", source, "Для «Извлечения Малигаро» выберите «Совершенство Малигаро» в узле «Большое ограбление».")
		return ""
	}
	if index >= len(attacks) || attacks[index].Damage[g.Level] <= 0 {
		warn(r, source, "Для выбранной части «Извлечения Малигаро» нет данных этого уровня.")
		return ""
	}
	a := clientmeta.Actions(g.ID)[0].Root
	extraction := a.Parts[0]
	radius := extraction.Value(g.Level, "active_skill_base_area_of_effect_radius")
	maligaroStats(m, r, g, a)
	if !inImpaleExtractionRange(m, r, source, "Извлечения Малигаро", radius) {
		return ""
	}
	main, off := c.held(m, "Weapon 1"), c.held(m, "Weapon 2")
	kind := armedHit(m, r, source, g, attacks[index], index, main, off)
	if kind == "" {
		return ""
	}
	if index == 0 && extraction.Has("cannot_impale") {
		r.Modifiers.Add("CannotImpale", modifier.Base, 1, source)
	}
	r.Stats["MaligaroHits"] = 1
	warn(r, source, "Показан один базовый удар выбранной части по цели в области извлечения. Накопление проколов, извлечение из трупов, усиление и полёт нескольких осколков требуют отдельного расчёта.")
	return kind
}

func maligaroStats(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action) {
	channelStats(m, r, g, a)
	p := a.Parts[0]
	const targets = "blade_vortex_number_of_extractions_per_use_time"
	s := r.Stats
	s["AverageHitOnly"] = 1
	s["MaligaroTargetsPerAttack"] = p.Value(g.Level, targets) + math.Floor(a.QualityBonus(g.Quality, targets))
	s["MaligaroImpaleLimit"] = p.Value(g.Level, "number_of_allowed_maligaros_perfection_stacks")
	s["MaligaroChannelStartPct"] = p.Value(g.Level, "channel_start_duration_as_%_of_use_time")
	s["MaligaroChannelEndPct"] = p.Value(g.Level, "channel_end_duration_as_%_of_use_time")
}
