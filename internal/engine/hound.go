package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type houndAura struct {
	creature            *creature
	start, life, damage float64
}

func (a *actionSeries) houndAura(m build.Model, r *calculation.Result) {
	c := a.creature
	mods := a.owner.damage.Mods
	life := math.Floor(clientmeta.AllyLife(c.level) * clientmeta.HoundLifePct() / 100)
	life = mods.Resolve("MinionLife", nil).Apply(configured(m, "minionLifeBase", life), modifier.Exact)
	life = math.Floor(life * (1 + a.root(packLife)/100))
	base := life * a.root("infernal_familiar_minion_burns_for_%_max_life") / 100
	radius := a.root("infernal_familiar_minion_burn_radius") / 10
	if configured(m, "enemyDistance", 0) > radius {
		base = 0
	}
	fire := mods.Resolve("MinionDamage", nil).Apply(base, modifier.Exact) * c.more
	taken := max(0, 1-a.owner.damage.Target.Resist["Fire"]/100)
	c.basic.actor.hound = &houndAura{c, c.last, life, fire * clientmeta.Ailments().IgnitePct / 100 * taken}
	r.Stats[fmt.Sprintf("Group%dHoundRadiusMetres", a.owner.index)] = radius
}

// После взрыва уже наложенный поджог догорает без обновления.
func (a *houndAura) contribute(part *native.Contribution, s map[string]float64, index int) {
	prefix := fmt.Sprintf("Group%dHound", index)
	s[prefix+"MaximumLife"] = a.life
	seconds := s["RotationSeconds"]
	if seconds <= 0 || a.start >= a.creature.stop || a.damage <= 0 {
		return
	}
	duration := max(0, min(seconds, a.creature.stop+clientmeta.Ailments().IgniteSeconds)-a.start)
	part.Ignite = a.damage * duration / seconds
	s[prefix+"IgniteSeconds"] = duration
	s[prefix+"IgniteDPS"] = part.Ignite
}
