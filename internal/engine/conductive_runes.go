package engine

import (
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const conductiveRunesAction = "ConductiveRunesPlayer"
const stolenRunesAction = "AscendancyConductiveRunesPlayer"

func conductiveAction(id string) bool { return id == conductiveRunesAction || id == stolenRunesAction }

func conductiveSkill(id string) bool {
	return id == "Metadata/Items/Gems/SkillGemConductiveRunes" || id == "Metadata/Items/Gems/SkillGemAscendancyConductiveRunes"
}

type conductiveRunes struct {
	hit                                        *childAttack
	created, limit, contacts                   int
	arming, contactDelay, detonation, lifetime float64
}

type conductiveRune struct {
	source *conductiveRunes
	expiry float64
}

func describeConductiveRunes(r *calculation.Result, skill build.Gem, a clientmeta.Action, source string) {
	s := r.Stats
	root := a.Parts[0]
	s["WardCost"] = a.Timing(skill.Level).Cost["Ward"]
	s["ConductiveRuneCount"] = root.Value(skill.Level, "rune_hazard_number_of_runes_to_create")
	s["ConductiveRuneLimit"] = root.Value(skill.Level, "rune_hazard_base_number_of_runes_allowed")
	s["ConductiveRuneLifetime"] = root.Value(skill.Level, "base_skill_effect_duration") / 1000
	for _, delay := range []struct{ stat, key string }{
		{"ConductiveRuneArmingSeconds", "rune_hazard_arming_time_ms"},
		{"ConductiveRuneDetonationSeconds", "rune_hazard_detonate_time_ms"},
	} {
		s[delay.stat] = max(0, root.Value(skill.Level, delay.key)+a.QualityBonus(skill.Quality, delay.key)) / 1000
	}
	assumption(r, source, "Число контактов за применение задано сценарием. Цель остаётся в области до взрыва. При превышении предела самые старые невзорвавшиеся руны исчезают.")
}

func (c *Calculator) prepareConductiveRunes(m build.Model, r *calculation.Result, g *damageGroup) {
	if g.rite == nil || !conductiveAction(g.rite.id) {
		return
	}
	a := clientmeta.Actions(g.id)[0].Root
	if len(a.Parts) != 2 || !a.Has("NonWeaponAttack") || !a.Parts[1].Has("is_hazard") {
		return
	}
	p, level := a.Parts[1], g.rite.level
	s := g.damage.Stats
	if a.ID == stolenRunesAction && r.Stats["KalguurFreeGroup"] == float64(g.index) {
		s["WardCost"] = math.Floor(s["WardCost"] * r.Stats["WardCostFactor"])
	}
	if s["WardCost"] > r.Stats["MaxRunicWard"] {
		missing(r, "rotation.ward", "Для проводящих рун нужно увеличить запас рунической защиты.")
	}
	s["ConductiveRuneLifetime"] = g.damage.Mods.Resolve("SkillDuration", nil).Apply(s["ConductiveRuneLifetime"], modifier.Exact)
	base := c.conductiveBase(m, g, p, level)
	a.Parts = []clientmeta.Part{p}
	d := partDamage(base, a, level)
	d.Stats["AttackDamagePct"] = p.Damage[level] / 100
	d.Stats["SequencePart"] = 1
	d.Stats["ConductiveRuneStrike"] = 1
	hit := &childAttack{hit: &damageGroup{id: p.ID, index: g.index, damage: d, automatic: true, grantedAttack: true}}
	g.children = append(g.children, hit)
	g.conductive = &conductiveRunes{
		hit: hit, created: int(s["ConductiveRuneCount"]), limit: int(s["ConductiveRuneLimit"]),
		contacts: int(configured(m, "conductiveRuneContacts", 1)),
		arming:   s["ConductiveRuneArmingSeconds"], detonation: s["ConductiveRuneDetonationSeconds"],
		contactDelay: configured(m, "conductiveRuneContactSeconds", 0), lifetime: s["ConductiveRuneLifetime"],
	}
	if !d.Mods.Resolve("CannotElectrocute", nil).Known {
		d.Stats["ElectrocuteMultiplier"] = d.Mods.Resolve("ElectrocuteBuildup", nil).Apply(1, modifier.Exact) *
			(1 + p.Value(level, "active_skill_electrocutes_as_though_dealt_damage_+%_final")/100)
	}
}

func (c *Calculator) conductiveBase(m build.Model, g *damageGroup, p clientmeta.Part, level int) native.SkillDamage {
	base := g.damage
	base.Mods = slices.DeleteFunc(slices.Clone(g.damage.Mods), func(x modifier.Modifier) bool {
		return strings.HasSuffix(x.Source, ".weaponLocal")
	})
	base.Mods.Add("AddedMin.lightning", modifier.Base, p.Value(level, "main_hand_weapon_minimum_lightning_damage"), p.ID)
	base.Mods.Add("AddedMax.lightning", modifier.Base, p.Value(level, "main_hand_weapon_maximum_lightning_damage"), p.ID)
	result := calculation.Result{Stats: base.Stats, Modifiers: base.Mods}
	// В снимке 27398086 оба набора рун имеют 700 в поле 24
	// GrantedEffectStatSetsPerLevel основного действия на всех 40 уровнях.
	addCritical(&result, 7, p.ID)
	encounter, _ := c.encounter(m, &result)
	base.Stats["HitChance"] = encounter.AttackChance(result.Stats, result.Modifiers)
	if result.Modifiers.Resolve("AlwaysHit", nil).Known {
		base.Stats["HitChance"] = 100
	}
	base.Mods = result.Modifiers
	return base
}

func (f *fight) placeConductiveRunes(v *conductiveRunes) {
	if v == nil || v.limit <= 0 || v.lifetime <= 0 {
		return
	}
	f.conductiveLive = slices.DeleteFunc(f.conductiveLive, func(r *conductiveRune) bool { return r.expiry <= f.now+timeEpsilon })
	at := f.now + v.arming + v.contactDelay
	for i := range v.created {
		r := &conductiveRune{source: v, expiry: f.now + v.lifetime}
		f.conductiveLive = append(f.conductiveLive, r)
		if i < v.contacts && at+timeEpsilon < r.expiry {
			f.queueAttack(scheduledAttack{at: at, rune: r})
		}
	}
	f.gems.add("ConductiveRunesPlaced", float64(v.created))
	if excess := len(f.conductiveLive) - v.limit; excess > 0 {
		f.gems.add("ConductiveRunesReplaced", float64(excess))
		f.conductiveLive = slices.Delete(f.conductiveLive, 0, excess)
	}
}

func (r *conductiveRune) activate(f *fight) {
	v := r.source
	i := slices.Index(f.conductiveLive, r)
	if i < 0 || r.expiry <= f.now+timeEpsilon {
		return
	}
	f.conductiveLive = slices.Delete(f.conductiveLive, i, i+1)
	f.gems.add("ConductiveRunesActivated", 1)
	v.hit.casts++
	f.queueAttack(scheduledAttack{at: f.now + v.detonation, hit: v.hit.hit, factor: 1})
}
