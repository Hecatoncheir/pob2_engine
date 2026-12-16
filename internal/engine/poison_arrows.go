package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func poisonArrowStats(r *calculation.Result, g build.Gem, source string) {
	a := clientmeta.Actions(g.ID)[0].Root
	if !validPoisonCloud(a, g.Level) {
		warn(r, source, "Не найдены параметры отравления стрелой или взрыва газа этого уровня.")
		return
	}
	cloud := a.Parts[1]
	s := r.Stats
	s["PoisonArrowLevel"] = float64(g.Level)
	s["GemEffectSeconds"] = cloud.Stats["base_skill_effect_duration"] / 1000
	s["PoisonArrowCloudPct"] = cloud.Damage[g.Level] / 100
	if a.ID == "PoisonBurstArrowPlayer" {
		s["BaseSkillRadius"] = cloud.Value(g.Level, "active_skill_base_area_of_effect_radius")
		quality := a.QualityBonus(g.Quality, "active_skill_poison_effect_+%_final")
		r.Modifiers.Add("PoisonMagnitude", modifier.More, quality, source)
		assumption(r, source+".poison", "Вспышка возникает при попадании стрелы. Для неё взяты отдельный множитель атаки и длительность эффекта из клиента. Шанс попадания усредняется.")
		return
	}
	s["GasExplosionAttackPct"] = a.Parts[2].Damage[g.Level] / 100
	assumption(r, source+".cloud", "Стрела создаёт газ на земле. Цель остаётся в области, пока газ не рассеется или не взорвётся от детонатора. В перекрывающихся облаках действует сильнейший некротический яд.")
}

func validPoisonCloud(a clientmeta.Action, level int) bool {
	if len(a.Parts) < 2 {
		return false
	}
	p := a.Parts[1]
	if !p.Has("display_skill_poisons_without_hit") || p.Damage[level] <= 0 || p.Stats["base_skill_effect_duration"] <= 0 {
		return false
	}
	if a.ID == "PoisonBurstArrowPlayer" {
		return p.Has("poison_duration_is_skill_duration")
	}
	return len(a.Parts) == 3 && p.Has("display_fake_attack_hit_gas_poison") && a.Parts[2].Damage[level] > 0
}

func (g *damageGroup) preparePoisonCloud(level int) {
	a := clientmeta.Actions(g.id)[0].Root
	cloud := a.Parts[1]
	source := clientmeta.Action{ID: cloud.ID, Kind: "attack", Parts: []clientmeta.Part{cloud}, Tags: []string{"Attack", "Area"}}
	d := partDamage(g.partBase(), source, level)
	s := g.damage.Stats
	dose := d.CloudDose(s["SkillEffectSeconds"])
	g.timedPoison = true
	if a.ID == "PoisonBurstArrowPlayer" {
		g.burst = &dose
		return
	}
	g.gas = &gasSource{
		unconditional: true, rate: dose.DPS,
		explosion: g.childPart(a.Parts[2], level, nil),
		duration:  s["SkillEffectSeconds"], radius: s["SkillRadius"] / 10,
		growth: cloud.Value(level, "active_skill_ground_effect_radius_+%_final_per_second") / 100,
		cap:    cloud.Value(level, "active_skill_ground_effect_radius_+%_final_per_second_max") / 100,
	}
}
