package engine

import (
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

const verisiumAction = "PoweredByVerisiumPlayer"
const verisiumDuration = "verisium_infusion_duration_+%"

func describeVerisium(r *calculation.Result, skill build.Gem, a clientmeta.Action, source string) {
	s := r.Stats
	s["WardCost"] = a.Timing(skill.Level).Cost["Ward"]
	s["VerisiumPerCast"] = a.Parts[0].Value(skill.Level, "verisium_infusion_skill_number_of_verisium_infusion_to_grant")
	s["VerisiumDuration"] = 20 * (1 + a.QualityBonus(skill.Quality, verisiumDuration)/100)
	assumption(r, source+".verisium", "Насыщения выдаются после сотворения за барьер, без подбора остатков. При расходовании огненного насыщения «Огненным шаром» веризий используется вторым. Другие потребители стихийных насыщений пока не подключены.")
}

// Остатки и умение используют один предел. Бонус качества умения может
// дать более долгий срок, чем у остатка, подобранного позже.
func (v *fireSupply) grant(expiry float64) bool {
	if len(v.verisium) >= v.verisiumLimit {
		return false
	}
	i, _ := slices.BinarySearch(v.verisium, expiry)
	v.verisium = slices.Insert(v.verisium, i, expiry)
	return true
}

func (f *fight) generateVerisium(g *damageGroup) {
	s := g.damage.Stats
	v := &f.rewards.infusions
	v.advance(f.now)
	for range int(s["VerisiumPerCast"]) {
		if v.grant(f.now + s["VerisiumDuration"]) {
			f.gems.add("VerisiumGenerated", 1)
		} else {
			f.gems.add("VerisiumOverflow", 1)
		}
	}
}

// Не занимаем время героя попытками оплатить недоступное умение.
func (f *fight) readyForVerisium(g *damageGroup) bool {
	if g.ready > f.now+timeEpsilon {
		return false
	}
	w := &f.chainState
	cost := g.damage.Stats["WardCost"]
	need := cost - *w.pool(f)
	if need <= timeEpsilon {
		return true
	}
	g.ready = f.seconds
	if w.regen > 0 && w.capacity >= cost {
		g.ready = min(f.seconds, f.now+need/w.regen)
	}
	return false
}

func (p *rotationPlan) prepareInfusionSources(r *calculation.Result) {
	b := &p.fight.rewards
	for _, g := range p.manual {
		if g.damage.Stats["VerisiumPerCast"] > 0 && g.damage.Stats["WardCost"] > r.Stats["MaxRunicWard"] {
			missing(r, "rotation.ward", "Для получения насыщений веризием нужен достаточный запас рунической защиты.")
		}
		if (g.index == b.main && g.bonus("VerisiumOnKill") > 0) || g.damage.Stats["VerisiumPerCast"] > 0 {
			b.infusions.canDrop = true
		}
	}
}
