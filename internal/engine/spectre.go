package engine

import (
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func reserveSpectres(m build.Model, r *calculation.Result, index int, gems []build.Gem) {
	cost := configured(m, "spectreSpiritCost", 0)
	if cost <= 0 {
		missing(r, gemSource(index, 1, gems[0]), "Укажите резерв за одного привязанного призрака. Без стоимости призрак исключён из ротации.")
		return
	}
	count := int(summonCount(m, index, gems[0].ID))
	reserveWithBase(r, index, gems, count, cost)
}

func spectreBase(r *calculation.Result, g build.Gem, source string) bool {
	if g.ID != clientmeta.SpectreGem {
		return false
	}
	a := clientmeta.Actions(g.ID)[0].Root
	bonus := a.Parts[0].Value(g.Level, "active_skill_hidden_minion_damage_+%_final")
	r.Modifiers.Add("MinionDamage", modifier.More, bonus, source)
	quality := a.QualityBonus(g.Quality, "active_skill_minion_damage_+%_final")
	r.Modifiers.Add("MinionDamage", modifier.More, quality, source+".quality")
	return true
}

func (g *damageGroup) spectreProfile(m build.Model, r *calculation.Result, v *clientmeta.Minion) bool {
	source := fmt.Sprintf("gem.%d.spectre", g.index)
	v.AttackMS = 1000 * configured(m, "spectreAttackSeconds", 0)
	if v.AttackMS <= 0 || configured(m, "minionBaseHit", 0) <= 0 {
		missing(r, source, "Для призрака укажите базовый физический урон и время его обычной атаки. Особые умения конкретного монстра не моделируются.")
		return false
	}
	assumption(r, source, "Профиль призрака задан вручную для обычной физической атаки. Особые умения монстра в него не входят.")
	return configured(m, "spectreSpiritCost", 0) > 0
}
