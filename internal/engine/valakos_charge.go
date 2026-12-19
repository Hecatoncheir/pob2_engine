package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	valakosChargeGem    = "Metadata/Items/Gems/SkillGemValakosCharge"
	valakosChargeAction = "ValakosChargePlayer"
	lightningCoilBase   = "Metadata/Items/Armours/BodyArmours/FourBodyStrDex8"
)

func (c *Calculator) addValakosCharge(m build.Model, r *calculation.Result, g build.Gem, source string) string {
	item, err := findItem(m, m.Slots["Body Armour"])
	if err != nil || !c.parseItem(item.Raw).isNamedUnique(lightningCoilBase, "Lightning Coil", "Электрошок") {
		diagnostic(r, "missing", source, "Для «Натиска Валако» нужен уникальный доспех «Электрошок».")
		return ""
	}
	a := clientmeta.Actions(g.ID)[0].Root
	buff, bolt := a.Parts[0], a.Parts[1]
	s := r.Stats
	setValakoStats(r, g, a)
	if !valakoTarget(m, r, source) {
		return ""
	}
	lo := bolt.Value(g.Level, "spell_minimum_base_lightning_damage")
	hi := bolt.Value(g.Level, "spell_maximum_base_lightning_damage")
	if g.StatSet > len(a.Parts) || lo <= 0 || hi < lo {
		warn(r, source, "Для выбранной части «Натиска Валако» нет диапазона урона этого уровня.")
		return ""
	}
	s["AverageHitOnly"], s["ValakoTriggers"] = 1, 1
	applyValakoBolt(r, bolt, g.Level, source)
	r.Modifiers.Add("Triggered", modifier.Base, 1, source)
	r.Modifiers.Add("Seconds", modifier.Base, s["BaseCooldown"], source)
	addCritical(r, buff.Critical[g.Level]/100, source)
	warn(r, source, "Оценён один разряд по первой цели при заполненном заряде. Лишний урон, накопление между попаданиями, повторные срабатывания и переходы между целями пока не моделируются.")
	return addGemDamage(r, []any{"lightning", lo, hi}, source)
}

func setValakoStats(r *calculation.Result, g build.Gem, a clientmeta.Action) {
	buff, bolt := a.Parts[0], a.Parts[1]
	s := r.Stats
	s["BaseSkillRadius"] = buff.Value(g.Level, "active_skill_base_area_of_effect_radius")
	s["ValakoLightningThreshold"] = buff.Value(g.Level, "cast_on_damage_taken_threshold")
	s["ValakoChains"] = bolt.Value(g.Level, "number_of_chains") + math.Floor(a.QualityBonus(g.Quality, "number_of_chains"))
	s["ValakoChainDistanceMetres"] = bolt.Value(g.Level, "arc_chain_distance") / 10
}

func valakoTarget(m build.Model, r *calculation.Result, source string) bool {
	s := r.Stats
	damage := configured(m, "valakoLightningHitDamage", 0)
	if s["ValakoLightningThreshold"] <= 0 || damage < s["ValakoLightningThreshold"] {
		missing(r, "valakoLightningHitDamage", "Для разряда укажите полученный урон молнией от попаданий, достигший порога.")
		return false
	}
	area := r.Modifiers.Resolve("SkillArea", nil).Apply(1, modifier.Exact)
	if configured(m, "enemyDistance", 0) > s["BaseSkillRadius"]*math.Sqrt(max(0, area))/10+timeEpsilon {
		diagnostic(r, "info", source, "Первая цель за пределами области «Натиска Валако».")
		return false
	}
	return true
}

func applyValakoBolt(r *calculation.Result, p clientmeta.Part, level int, source string) {
	if p.Has("never_shock") {
		r.Modifiers.Add("CannotShock", modifier.Base, 1, source)
	}
	if p.Has("base_lightning_damage_can_electrocute") {
		threshold := 1 + p.Value(level, "electrocute_threshold_+%_final")/100
		r.Modifiers.Add("CanElectrocute", modifier.Base, 1, source)
		r.Modifiers.Add("ElectrocuteBuildup", modifier.More, 100/threshold-100, source)
		if !r.Modifiers.Resolve("CannotElectrocute", nil).Known {
			r.Stats["ElectrocuteMultiplier"] = r.Modifiers.Resolve("ElectrocuteBuildup", nil).Apply(1, modifier.Exact)
		}
	}
}
