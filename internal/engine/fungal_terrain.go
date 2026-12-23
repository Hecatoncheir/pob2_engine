package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"slices"
)

const fungalTerrainGem = "Metadata/Items/Gems/SkillGemFungalTerrain"

func addFungalTerrain(m build.Model, r *calculation.Result, g build.Gem, source string) string {
	a := clientmeta.Actions(g.ID)[0].Root
	bed, burst := a.Parts[0], a.Parts[1]
	s := r.Stats
	s["FungalMushroomLimit"] = bed.Value(g.Level, "fungal_terrain_maximum_mushrooms")
	s["FungalMushroomsPerUse"] = bed.Value(g.Level, "fungal_terrain_number_of_mushrooms_per_use")
	s["FungalMushroomSeconds"] = bed.Value(g.Level, "base_skill_effect_duration") / 1000
	if timing := a.Timing(g.Level).Cast; timing > 0 && !r.Modifiers.Resolve("Seconds", nil).Known {
		r.Modifiers.Add("Seconds", modifier.Base, timing, source+".castTime")
	}
	addCastTime(r, g.ID, source)
	s["FungalSporeBaseDPS"] = rules.Number("dot_per_second", burst.Value(g.Level, "fungal_terrain_spore_cloud_physical_damage_per_minute"))
	s["FungalSporeSeconds"] = burst.Value(g.Level, "base_secondary_skill_effect_duration") / 1000
	s["FungalHinderOnHitPct"] = burst.Value(g.Level, "fungal_terrain_hinder_on_hit_%")
	if m.Config["fungalMushroomContact"].Value != "true" {
		if g.StatSet != 2 {
			assumption(r, source, "Грибы посажены вне пути цели. Для взрыва включите контакт с грибом, для урона облака — контакт со спорами.")
			return ""
		}
		missing(r, "fungalMushroomContact", "Для оценки удара укажите взрыв гриба рядом с целью.")
		return ""
	}
	damage := clientmeta.Variants(g.ID)[2].Damage[g.Level]
	if len(damage) != 3 {
		warn(r, source, "Для взрыва гриба нет диапазона урона этого уровня.")
		return ""
	}
	fungalBurstModifiers(m, r, g, source, bed, burst)
	assumption(r, source, "Цель касается указанного числа грибов каждой посадки после задержки. При переполнении первыми исчезают старые грибы. Перекрывающиеся облака обновляют срок без сложения урона.")
	return addGemDamage(r, damage, source)
}

func fungalBurstModifiers(m build.Model, r *calculation.Result, g build.Gem, source string, bed, burst clientmeta.Part) {
	s := r.Stats
	s["FungalMushroomHits"] = 1
	if m.Config["fungalMushroomEarlyOther"].Value == "true" {
		penalty := bed.Value(g.Level, "hazard_damage_+%_final_for_first_500_ms_when_not_killed_by_self")
		r.Modifiers.Add("Damage.hit", modifier.More, penalty, source)
		s["FungalMushroomEarlyLessPct"] = -penalty
	}
	if burst.Has("is_area_damage") {
		r.Modifiers.Add("AreaSpell", modifier.Base, 1, source)
	}
	if burst.Has("spell_damage_modifiers_apply_to_skill_dot") {
		s["FungalSporeSpellDamage"] = 1
	}
	addCritical(r, burst.Critical[g.Level]/100, source)
}

func estimateFungalSpores(m build.Model, r *calculation.Result) {
	s := r.Stats
	if s["FungalMushroomHits"] == 0 || m.Config["fungalSporeContact"].Value != "true" {
		return
	}
	scope := modifier.Scope{"physical": true, "area": true, "dot": true, "spell": s["FungalSporeSpellDamage"] > 0}
	amount := r.Modifiers.Resolve("Damage", scope)
	s["FungalSporeContactDPS"] = max(0, amount.Apply(s["FungalSporeBaseDPS"], modifier.Exact)) * (1 - s["FungalMushroomEarlyLessPct"]/100)
}

type mushroomBed struct {
	placed, limit, contacts int
	delay, lifetime         float64
	active                  []*mushroom
}

type mushroom struct{ end float64 }

func (g *damageGroup) prepareMushrooms(m build.Model) {
	s := g.damage.Stats
	v := &mushroomBed{placed: int(s["FungalMushroomsPerUse"]), limit: int(s["FungalMushroomLimit"])}
	v.contacts = min(v.placed, int(configured(m, "hazardsCrossed", 1)))
	v.delay = configured(m, "hazardDelay", 1)
	if s["FungalMushroomEarlyLessPct"] > 0 {
		v.delay = min(v.delay, .5-timeEpsilon)
	}
	if v.delay < g.bonus("HazardArmSeconds") {
		v.contacts = 0
	}
	v.lifetime = effectSeconds(g.damage.Mods, s["FungalMushroomSeconds"]*1000)
	g.mushrooms = v
	g.damage.Target.HitsPerUse = 1
	if s["FungalSporeContactDPS"] > 0 {
		s["Duration"] = effectSeconds(g.damage.Mods, s["FungalSporeSeconds"]*1000)
		g.damage.DotType = "Physical"
		s["DotDPS"] = s["FungalSporeContactDPS"]
	}
}

func (v *mushroomBed) plant(f *fight, g *damageGroup, factor float64) {
	if v.limit <= 0 {
		return
	}
	v.active = slices.DeleteFunc(v.active, func(p *mushroom) bool { return p.end <= f.now+timeEpsilon })
	for i := range v.placed {
		if len(v.active) >= v.limit {
			v.active[0].end = f.now
			v.active = v.active[1:]
			f.gems.add("FungalReplaced", 1)
		}
		p := &mushroom{end: f.now + v.lifetime}
		v.active = append(v.active, p)
		f.gems.add("FungalPlanted", 1)
		if i < v.contacts && v.delay < v.lifetime {
			v.contact(f, g, p, factor)
		}
	}
}

func (v *mushroomBed) contact(f *fight, g *damageGroup, p *mushroom, factor float64) {
	at := f.now + v.delay
	if at > f.seconds+timeEpsilon {
		return
	}
	trigger := func(f *fight) {
		if f.now+timeEpsilon >= p.end {
			return
		}
		p.end = f.now
		f.gems.add("FungalExplosions", 1)
		f.gems.add("FungalHinders", g.damage.ExpectedHits()*g.damage.Stats["FungalHinderOnHitPct"]/100)
		f.extraStrike(g, factor)
	}
	if v.delay <= timeEpsilon {
		trigger(f)
		return
	}
	f.queueAttack(scheduledAttack{at: at, event: trigger})
}
