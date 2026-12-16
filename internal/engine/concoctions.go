package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Клиент задаёт собственный диапазон основной руки. Переносить на него
// базу, критический шанс или скорость экипированного оружия нельзя.
func flaskHit(m build.Model, r *calculation.Result, source string, g build.Gem, choice clientmeta.Attack) string {
	a := clientmeta.Actions(g.ID)[0].Root
	p := a.Parts[0]
	if !a.FlaskThrow() || len(p.Base[g.Level]) == 0 {
		warn(r, source, "Для этого уровня смеси нет базового урона.")
		return ""
	}
	w := weaponStats{Speed: 1000 / p.Stats["main_hand_base_weapon_attack_duration_ms"], Crit: p.Critical[g.Level] / 100}
	for _, kind := range []string{"physical", "cold", "fire", "lightning", "chaos"} {
		low, high := p.Value(g.Level, "main_hand_weapon_minimum_"+kind+"_damage"), p.Value(g.Level, "main_hand_weapon_maximum_"+kind+"_damage")
		if kind == "physical" {
			w.Min, w.Max = low, high
		} else if high > 0 {
			addRange(r, kind, weaponStats{Min: low, Max: high}, 1, source)
		}
	}
	r.Stats["FlaskThrowCost"] = p.Stats["flask_throw_base_charges_used"]
	r.Stats["FlaskBaseRadius"] = (p.Stats["active_skill_base_area_of_effect_radius"] + a.QualityBonus(g.Quality, "active_skill_base_area_of_effect_radius")) / 10
	flaskProperties(r, source, g, a)
	if count := r.Stats["FlaskSecondaryProjectiles"]; count > 0 {
		r.Stats["FlaskSecondaryTargets"] = min(count, configured(m, "nearbyIgnitedEnemies", 0))
	}
	attackHit(r, w, source, source+".flask", g, choice)
	assumption(r, source+".flask", "Расчёт начинается с полного флакона маны. Бросок пропускается, если к моменту применения не хватает зарядов. Урон и скорость смеси взяты из действия клиента.")
	return "physical"
}

func flaskProperties(r *calculation.Result, source string, g build.Gem, a clientmeta.Action) {
	p := a.Parts[0]
	value := func(k string) float64 { return p.Value(g.Level, k) + a.QualityBonus(g.Quality, k) }
	switch a.ID {
	case "FulminatingConcoctionPlayer":
		r.Modifiers.Add("ShockChance", modifier.More, value("active_skill_shock_chance_+%_final"), source)
		r.Modifiers.Add("ShockMagnitude", modifier.More, value("active_skill_shock_effect_+%_final"), source)
	case "BleedingConcoctionPlayer":
		r.Modifiers.Add("BleedChance", modifier.Base, value("base_chance_to_inflict_bleeding_%"), source)
		r.Modifiers.Add("AggravateOnAttack", modifier.Base, value("base_aggravate_bleeding_on_attack_hit_chance_%"), source)
	case "ShatteringConcoctionPlayer":
		r.Modifiers.Add("FreezeDuration", modifier.Increase, value("freeze_duration_+%"), source)
		r.Modifiers.Add("ExposureEffect", modifier.Increase, value("exposure_effect_+%"), source)
		r.Modifiers.Add("ExposureAllMS", modifier.Base, 4000, source)
		assumption(r, source+".exposure", "Время восприимчивости принято равным 4 секундам. Она влияет на следующие попадания.")
	case "ExplosiveConcoctionPlayer":
		r.Modifiers.Add("IgniteChance", modifier.More, value("active_skill_ignite_chance_+%_final"), source)
		if len(a.Parts) != 2 || a.Parts[1].Damage[g.Level] <= 0 {
			warn(r, source, "Нет параметров дополнительных бутылей.")
			return
		}
		key := "explosive_concoction_number_of_secondary_projectiles"
		r.Stats["FlaskSecondaryProjectiles"] = a.Parts[1].Value(g.Level, key) + a.QualityBonus(g.Quality, key)
		r.Stats["FlaskSecondaryAttackPct"] = a.Parts[1].Damage[g.Level] / 100
		assumption(r, source+".secondary", "Малые бутыли нацелены на подожжённых врагов поблизости. Их урон не прибавляется к DPS по основной цели.")
	case "AcidicConcoctionPlayer":
		acidStats(r, source, g, a)
	default:
		warn(r, source, "Неизвестны дополнительные эффекты смеси.")
	}
}

// Вторая часть не поджигает цель. Отдельно показываем только прямой
// урон по соседям с теми же защитными параметрами, что у основной цели.
func (g *damageGroup) reportSmallFlasks(s map[string]float64, prefix string, seconds float64) {
	stats := g.damage.Stats
	targets := stats["FlaskSecondaryTargets"]
	if targets <= 0 || g.strikes <= 0 || seconds <= 0 {
		return
	}
	d := g.meanDamage().Scaled(stats["FlaskSecondaryAttackPct"] / stats["AttackDamagePct"])
	d.Target = singleTarget(d.Target)
	rate := targets * g.strikes / seconds
	dps := d.Calculate(rate, nil).Hits
	s[prefix+"SmallFlaskHits"] = targets * g.strikes * d.ExpectedHits()
	s[prefix+"SmallFlaskDPS"] = dps
	s["NearbyTargetDPS"] += dps
}
