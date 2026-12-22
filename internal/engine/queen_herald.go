package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	queenHeraldAction = "UniqueAtziriHeraldPlayer"
	bloodExplosionPct = "skill_herald_bleeding_enemies_explode_for_%_blood_loss_as_unscalable_physical_damage"
)

// Взрыв центрирован на убитом враге. Его область не меняет основную атаку.
func bloodExplosionArea(g build.Gem, r *calculation.Result, part clientmeta.Part, local modifier.List, prefix string) {
	mods := append(utilityModifiers(r), local...)
	base := part.Value(g.Level, "active_skill_base_area_of_effect_radius")
	area := mods.Resolve("SkillArea", nil).Apply(1, modifier.Exact)
	r.Stats[prefix+"ExplosionRadius"] = base * math.Sqrt(max(0, area))
	r.Stats[prefix+"ExplosionAreaPct"] = 100 * (area - 1)
}

func (c *Calculator) applyQueenHerald(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, mods modifier.List, source string) {
	if !c.hasQueenHeraldSource(m) {
		warn(r, source, "Для «Глашатая царицы» нужны перчатки «Проницательность Атзири».")
		return
	}
	part := a.Parts[1]
	bloodExplosionArea(g, r, part, mods, "QueenHerald")
	r.Stats["QueenHeraldExplosionPct"] = part.Value(g.Level, bloodExplosionPct)
	r.Stats["QueenHeraldExplosionQualityMore"] = a.QualityBonus(g.Quality, "active_skill_damage_+%_final")
	if configured(m, "baseKills", 0) > 0 && m.Config["bloodLossOnKill"].Value == "" {
		missing(r, "bloodLossOnKill", "Укажите накопленную кровопотерю убитых врагов для взрыва «Глашатая царицы».")
	}
	warn(r, source, "Сырой урон взрыва рассчитан для заданной кровопотери убитого врага и окружающих целей в радиусе. Для всех жертв приняты одна редкость и одинаковая кровопотеря. Момент появления трупов для других умений и порядок срабатывания вместе с Вестником крови не моделируются.")
}

func (c *Calculator) hasQueenHeraldSource(m build.Model) bool {
	item, err := findItem(m, m.Slots["Gloves"])
	if err != nil {
		return false
	}
	gloves := c.parseItem(item.Raw)
	const base = "Metadata/Items/Armours/Gloves/FourGloves"
	const en, ru = "Atziri's Acuity", "Проницательность Атзири"
	return gloves.isNamedUnique(base+"Str5", en, ru) ||
		stonefistAllocated(m) && gloves.isNamedUnique(base+"DexIntAscendancy", en, ru)
}

func (c clientScenario) queenHeraldExplosion() {
	s := c.s
	if s["QueenHeraldExplosionPct"] <= 0 || c.input("baseKills") < 1 || c.input("bloodLossOnKill") <= 0 {
		return
	}
	average := c.input("bloodLossOnKill") * s["QueenHeraldExplosionPct"] / 100
	average *= 1 + s["QueenHeraldExplosionQualityMore"]/100
	s["QueenHeraldExplosionAverage"] = average
	// На трупы, уже лежавшие на земле до боя, взрыв не влияет.
	kills := math.Floor(c.input("baseKills"))
	s["QueenHeraldExplosions"] = kills
	if c.m.Config["enemyRare"].Value == "true" || c.m.Config["enemyUnique"].Value == "true" {
		s["QueenHeraldRemainingCorpses"] = kills
	} else {
		s["QueenHeraldDestroyedCorpses"] = kills
	}
	if c.input("nearbyEnemies") == 0 {
		return
	}
	// Доля одного взрыва доступна, а суммирование двух эффектов на трупе не подтверждено.
	if s["HeraldBloodExplosionAverage"] <= 0 {
		s["NearbyPhysicalExplosionDamage"] += average * kills
	}
}
