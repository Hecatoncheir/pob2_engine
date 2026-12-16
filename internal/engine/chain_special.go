package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func checkStakeStock(m build.Model, r *calculation.Result) {
	if m.Config["initialStakes"].Value == "" && r.Stats["BoltsOnRoll"] == 0 {
		missing(r, "initialStakes", "Задайте начальное число кольев или способ пополнения магазина.")
	}
}

func (a *actionSeries) prepareSpecial(m build.Model) {
	a.frozen = m.Config["enemyFrozen"].Value == "true"
	if a.kind != "stakes" {
		return
	}
	s := a.owner.damage.Stats
	a.owner.stock.free = int(min(s["BoltCount"], s["InitialStakes"]))
	a.delay = a.child("base_skill_detonation_time") / 1000
	a.hits[1].damage.Stats["StakesPerImpalePct"] = a.Linked[0].Parts[1].Value(a.level, "graven_stakes_explosion_hit_damage_+%_final_per_impale_on_attached_target")
	n := math.Floor(configured(m, "enemyPower", 1) * a.child("inflict_X_impales_on_hit_per_monster_power"))
	mods := slices.Clone(a.hits[0].damage.Mods)
	mods.Add("SupportImpales", modifier.Base, n, "chain.stake")
	mods.Add("ImpaleMagnitude", modifier.More, a.child("active_skill_impale_magnitude_+%_final"), "chain.stake")
	a.hits[0].damage.Mods = mods
}

func (a *actionSeries) stake(f *fight) {
	f.extraStrike(a.hits[0], 1)
	a.attack(f, 1, f.now+a.delay, 1)
}

func (a *actionSeries) clawIndex(use int) int {
	return [...]int{0, 0, 1, 1, 1, 2}[use%6]
}

func (a *actionSeries) clawSpeed() float64 {
	part := a.Root.Parts[a.clawIndex(int(a.owner.uses))]
	return 1 + part.Stats["supplementary_stat_container_attack_speed_+%_final"]/100
}

func (a *actionSeries) claws(f *fight) {
	part := a.clawIndex(int(a.owner.uses) - 1)
	count := 1
	if part == 2 {
		count++
	}
	for range count {
		frozen := a.frozen || f.frost.until > f.now
		f.extraStrike(a.hits[part], 1)
		if !frozen {
			continue
		}
		chance := min(1, a.hits[part].damage.ExpectedHits())
		n := min(a.overlap, a.child("base_number_of_projectiles"))
		a.attack(f, 3, f.now+a.child("base_skill_detonation_time")/1000, n*chance)
	}
}
