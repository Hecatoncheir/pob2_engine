package engine

import (
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const worldcutterAction = "WorldcutterPlayer"

func worldcutterStats(m build.Model, r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	strike, blood, sand := a.Parts[0], a.Parts[1], a.Parts[2]
	channelStats(m, r, g, a)
	s := r.Stats
	s["WorldcutterEndPart"] = strike.Stats["channel_end_duration_as_%_of_use_time"] / 100
	s["FixedAttackSeconds"] = a.Timing(g.Level).Base
	limit := strike.Value(g.Level, "sword_slam_maximum_number_of_stages")
	more := strike.Value(g.Level, "world_cutter_damage_+%_final_per_additional_stage")
	stages := min(limit, max(1, configured(m, "worldcutterStages", 1)))
	s["WorldcutterStageLimit"], s["WorldcutterStages"], s["WorldcutterMorePerAdditionalStage"] = limit, stages, more
	s["WorldcutterRangePerStage"] = strike.Value(g.Level, "world_cutter_melee_range_+_per_stage") / 10
	s["WorldcutterBloodBaseDamagePerSecond"] = blood.Value(g.Level, "base_physical_damage_to_deal_per_minute") / 60
	s["WorldcutterBloodDuration"] = blood.Value(g.Level, "base_skill_effect_duration") / 1000
	s["WorldcutterBloodRadius"] = blood.Value(g.Level, "active_skill_base_area_of_effect_radius") / 10
	s["WorldcutterSandAttackPct"] = sand.Damage[g.Level] / 100
	s["WorldcutterSandDuration"] = sand.Value(g.Level, "base_skill_effect_duration") / 1000
	s["WorldcutterSandHitInterval"] = sand.Value(g.Level, "world_cutter_sand_hit_frequency_ms") / 1000
	if stages > 1 {
		r.Modifiers.Add("Damage.hit", modifier.More, (stages-1)*more, source+".worldcutterStages")
	}
	s["WorldcutterRangeBonusMetres"] = strike.Stats["melee_range_+"]/10 + stages*s["WorldcutterRangePerStage"]
	if s["ChannelHeldSeconds"] <= 0 {
		assumption(r, source, "Для Разрубателя миров приняты равные интервалы набора стадий. Для точного времени задайте длительность удержания. Выпуск занимает долю времени атаки по таблице клиента.")
	}
}

// У Worldcutter в таблице стоимости указана мана за применение,
// поэтому при удержании не вычисляем вторую цену за секунду.
func worldcutterRate(s map[string]float64, rate float64) float64 {
	end := s["WorldcutterEndPart"] / rate
	held := s["ChannelHeldSeconds"]
	if held <= 0 {
		held = (1/rate - end) * s["WorldcutterStages"] / s["WorldcutterStageLimit"]
	}
	held = max(held, s["ChannelMinSeconds"])
	s["ChannelHeldSeconds"], s["ChannelEndSeconds"] = held, end
	s["WorldcutterCycleSeconds"] = held + end
	return 1 / (held + end)
}

type worldcutter struct {
	wall                            *damageGroup
	duration, interval, groundUntil float64
}

func (g *damageGroup) prepareWorldcutter(m build.Model, r *calculation.Result) {
	s := g.damage.Stats
	if s["WorldcutterStages"] == 0 {
		return
	}
	blood, sand := m.Config["onBloodStance"].Value == "true", m.Config["onSandStance"].Value == "true"
	if blood && sand {
		missing(r, "onBloodStance", "Для Разрубателя миров выберите одну стойку. Учтён только основной удар.")
		return
	}
	duration := g.damage.Mods.Resolve("SkillDuration", nil)
	if blood {
		g.world = &worldcutter{duration: duration.Apply(s["WorldcutterBloodDuration"], modifier.Exact)}
		g.damage.DotType = "Physical"
		s["Duration"] = g.world.duration
		s["DotDPS"] = g.damage.Mods.Resolve("Damage", modifier.Scope{"dot": true, "physical": true, "area": true}).Apply(s["WorldcutterBloodBaseDamagePerSecond"], modifier.Exact)
		assumption(r, "rotation.worldcutter", "Цель остаётся на кровавой земле. Повторный удар обновляет её длительность.")
	}
	if sand {
		g.prepareWindWall(duration.Apply(s["WorldcutterSandDuration"], modifier.Exact))
		assumption(r, "rotation.worldcutter", "Цель остаётся в стене ветра. Первое попадание приходится на конец первого интервала.")
	}
}

func (g *damageGroup) prepareWindWall(duration float64) {
	s := g.damage.Stats
	part := clientmeta.Actions(g.id)[0].Root.Parts[2]
	// Бонус стадий усиливает удар мечом. У стены собственная шкала атаки.
	original := g.damage.Mods
	g.damage.Mods = slices.DeleteFunc(slices.Clone(original), func(m modifier.Modifier) bool { return strings.HasSuffix(m.Source, ".worldcutterStages") })
	wall := g.timedChild(part, int(s["ChannelLevel"]))
	g.damage.Mods = original
	g.world = &worldcutter{wall: wall.hit, duration: duration, interval: s["WorldcutterSandHitInterval"]}
}

func (f *fight) worldcutterImpact(g *damageGroup) {
	w := g.world
	if w == nil {
		return
	}
	if w.wall == nil {
		end := min(f.seconds, f.now+w.duration)
		start := max(f.now, w.groundUntil)
		f.arena.ground(start, end, g.damage.Stats["DotDPS"])
		f.gems.add("WorldcutterBloodSeconds", max(0, end-start))
		w.groundUntil = end
		return
	}
	if w.interval <= 0 {
		return
	}
	span := min(w.duration, f.seconds-f.now)
	hits := int(math.Floor((span + timeEpsilon) / w.interval))
	for i := 1; i <= hits; i++ {
		f.queueAttack(scheduledAttack{at: f.now + float64(i)*w.interval, hit: w.wall, factor: 1})
	}
}
