package engine

import (
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	toxicPustuleAction = "TriggeredToxicPustuleOnPoisonPlayer"
	toxicPustuleGem    = "Metadata/Items/Gems/SkillGemTriggeredToxicPustuleOnPoison"
)

func prepareToxicPustule(m build.Model, r *calculation.Result, g build.Gem, source string, main equipment) bool {
	if !slices.ContainsFunc(main.unknown, func(line unsupportedLine) bool {
		return trimImplicit(strings.ToLower(line.Line)) == "trigger toxic pustule when you poison an enemy"
	}) {
		diagnostic(r, "missing", source, "Для Toxic Pustules нужен кинжал со свойством срабатывания при отравлении в основной руке.")
		return false
	}
	p := clientmeta.Actions(g.ID)[0].Root.Parts[0]
	toxicPustuleStats(r, g.Level, p)
	if m.Config["toxicPustuleTriggered"].Value != "true" {
		missing(r, "toxicPustuleTriggered", "Укажите, что гнойник прикреплён к цели при отравлении.")
		return false
	}
	poison := max(0, configured(m, "toxicPustulePoisonDamage", 0))
	if poison > 0 && poison < r.Stats["ToxicPustulePoisonForMaximum"] {
		warn(r, source, "Промежуточное усиление взрыва от яда требует проверки. Доступны базовый взрыв и взрыв при достижении предела.")
		return false
	}
	if poison > 0 {
		r.Modifiers.Add("Damage.attack", modifier.More, r.Stats["ToxicPustuleMaxBurstMorePct"], source)
		r.Stats["BaseSkillRadius"] += p.Value(g.Level, "toxic_pustule_max_additional_burst_base_radius_+")
		r.Stats["ToxicPustuleBurstMorePct"] = r.Stats["ToxicPustuleMaxBurstMorePct"]
	}
	r.Modifiers.Add("PoisonChance", modifier.Base, p.Value(g.Level, "base_chance_to_poison_on_hit_%"), source)
	r.Stats["AverageHitOnly"], r.Stats["ToxicPustuleHits"] = 1, 1
	warn(r, source, "Показан один взрыв на цели после срабатывания. Задержка с накоплением яда, сверхрост побега, выбор оружия для двух кинжалов и повторные срабатывания пока не рассчитаны.")
	return true
}

func toxicPustuleStats(r *calculation.Result, level int, p clientmeta.Part) {
	s := r.Stats
	s["ToxicPustuleDetonationSeconds"] = p.Value(level, "base_skill_detonation_time") / 1000
	s["ToxicPustulePoisonForMaximum"] = p.Value(level, "toxic_pustule_poison_damage_taken_for_max_damage_and_area_bonus")
	s["ToxicPustulePoisonPerSpeedPct"] = p.Value(level, "toxic_pustule_duration_expires_1%_faster_per_x_poison_millidamage_taken") / 1000
	s["ToxicPustuleMaxBurstMorePct"] = p.Value(level, "toxic_pustule_max_burst_damage_+%_final_from_stored_poison")
}
