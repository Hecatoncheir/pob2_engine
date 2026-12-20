package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

const moltenCrashAction = "MoltenCrashPlayer"

func moltenCrashWeapon(main equipment) bool {
	return main.isNamedUnique("Metadata/Items/Weapons/TwoHandWeapons/Talismans/Talisman3Endgame", "Fury of the King", "Ярость Хозяина")
}

func (g *damageGroup) prepareMoltenCrash(m build.Model, r *calculation.Result) {
	a := g.series
	s := g.damage.Stats
	q := &terrainAttack{
		seconds: sequenceDuration(g, a.part, a.level),
		hits:    int(configured(m, "fissuresInRange", 1)),
		limit:   int(a.part.Value(a.level, "molten_crash_max_number_of_fissures") + g.bonus("FissureLimit")),
		bonus:   1 + a.other.Value(a.level, "active_skill_aftershock_damage_+%_final")/100,
	}
	a.terrain = q
	a.follow = &followup{normal: g.areaFollowup(a.other)}
	s["MoltenCrashFissureSeconds"] = q.seconds
	s["MoltenCrashFissureLimit"] = float64(q.limit)
	s["MoltenCrashRageCost"] = a.part.Value(a.level, "molten_crash_optionally_consume_X_rage_for_fissures")
	assumption(r, "attack.moltenCrash", "Оба удара приходятся на приземление и задевают цель. Дополнительная расселина создаётся за одну трату ярости. Повторные удары расселин огнём происходят при другом сотрясении в радиусе.")
}

func (f *fight) payCrash(g *damageGroup) {
	a := g.series
	q := a.terrain
	q.spent = 0
	cost := g.damage.Stats["MoltenCrashRageCost"]
	if cost <= 0 || f.rage.current < cost {
		return
	}
	if a.form.saved.take(g.bonus("SaveRagePct")/100) == 0 {
		f.rage.spend(cost)
		f.gems.add("MoltenCrashRageSpent", cost)
	}
	q.spent = int(a.part.Value(a.level, "molten_crash_number_of_additional_fissures_from_rage_consumption"))
}

func (f *fight) moltenCrash(g *damageGroup, factor float64) {
	a := g.series
	f.strikeOnce(g, factor)
	f.extraStrike(g, factor)
	a.secondaryHits++
	q := a.terrain
	n := int(a.part.Value(a.level, "number_of_branching_fissures")+g.damage.Stats["AdditionalFissures"]) + q.spent
	active := f.storeFissures(g, factor, n)
	f.gems.add("FissuresCreated", float64(n))
	f.gems.add("MoltenCrashExtraFissures", float64(q.spent))
	f.gems.stats["MoltenCrashPeakFissures"] = max(f.gems.stats["MoltenCrashPeakFissures"], float64(active))
}
