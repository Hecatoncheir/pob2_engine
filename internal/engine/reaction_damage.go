package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"maps"
	"slices"
	"strings"
)

func (a *actionSeries) reactionParts() {
	if _, ok := attackSequences[a.Root.ID]; ok {
		a.addHits(a.Root)
		for _, effect := range a.Linked {
			a.addHits(effect)
		}
		return
	}
	for _, effect := range a.Linked {
		for _, part := range effect.Parts {
			a.reactionPart(effect, part)
		}
	}
}

func (a *actionSeries) reactionPart(effect clientmeta.Action, part clientmeta.Part) {
	if a.kind == "weaver" || part.Has("base_deal_no_damage") {
		return
	}
	base := a.owner.damage
	h := &damageGroup{id: part.ID, index: a.owner.index, automatic: true, grantedAttack: true}
	h.damage = native.SkillDamage{Target: singleTarget(base.Target), Mods: slices.Clone(base.Mods), Stats: map[string]float64{"SequencePart": 1, "HitChance": 100}}
	if a.kind == "pool" {
		h.damage.DotType = "Physical"
		scale := base.Mods.Resolve("Damage", modifier.Scope{"physical": true, "dot": true, "area": true})
		dot := scale.Apply(part.Value(a.level, "base_physical_damage_to_deal_per_minute")/60, modifier.Exact)
		h.actor = &actorHit{dot: dot * max(0, 1-base.Target.Resist["Physical"]/100)}
	} else {
		applySpiritQuality(&h.damage, effect, a.quality)
		a.impactRadius(h.damage.Stats, effect, part)
		a.flatPart(&h.damage, effect, part)
	}
	a.hits = append(a.hits, h)
}

func (a *actionSeries) flatPart(d *native.SkillDamage, effect clientmeta.Action, p clientmeta.Part) {
	origin, kind := "spell", "spell"
	switch a.kind {
	case "powder":
		origin, kind = "secondary", "secondary"
		if p.Has("always_ignite") {
			chances := map[string]float64{}
			maps.Copy(chances, d.Target.Chance)
			chances["Ignite"] = 100
			d.Target.Chance = chances
		}
	case "chargedflame":
		origin, kind = "main_hand_weapon", "attack"
	case "mark", "rune":
		if p.Has("cannot_cause_bleeding") {
			d.Mods.Add("CannotBleed", modifier.Base, 1, p.ID)
		}
		origin, kind = "main_hand_weapon", "melee"
	}
	if pct := p.Value(a.level, "active_skill_ignite_chance_+%_final"); pct != 0 {
		d.Mods.Add("IgniteChance", modifier.More, pct, p.ID)
	}
	s := d.Stats
	s["AshOnHit"] = p.Value(a.level, "cover_in_ash_on_hit_%")
	if a.kind == "rune" {
		a.runeEffect(d, p)
	}
	v := calculation.Result{Modifiers: d.Mods}
	addCritical(&v, p.Critical[a.level]/100, "sequence."+p.ID)
	d.Mods = v.Modifiers
	scope := native.HitScope(kind, "physical")
	crit, bonus := native.CriticalStats(d.Mods, scope)
	s["CritChance"], s["CritBonus"] = crit, bonus
	amounts := a.partAmounts(p, origin)
	for _, typ := range damageElements {
		scope := native.HitScope(kind, strings.ToLower(typ))
		scope["area"] = effect.Has("Area")
		n := d.Mods.Resolve("Damage", scope).Apply(amounts[typ], modifier.Exact)
		s[typ+"Average"] = max(0, n) * (1 + crit*bonus/10000)
		s["AverageDamage"] += s[typ+"Average"]
	}
	s["HitDPS"] = s["AverageDamage"]
}

func (a *actionSeries) partAmounts(p clientmeta.Part, origin string) map[string]float64 {
	v := map[string]float64{}
	suffix := "_base_"
	mult := 1.
	if origin == "main_hand_weapon" {
		suffix = "_"
		mult = p.Damage[a.level] / 10000
	}
	for _, element := range damageElements {
		key := suffix + strings.ToLower(element) + "_damage"
		lo, hi := p.Value(a.level, origin+"_minimum"+key), p.Value(a.level, origin+"_maximum"+key)
		if a.kind == "chargedflame" {
			lo, hi = attackBounds(lo, hi, p.Damage[a.level])
			v[element] = (lo + hi) / 2
			continue
		}
		v[element] = (lo + hi) / 2 * mult
	}
	base := v["Physical"]
	for _, element := range damageElements[1:] {
		moved := base * p.Value(a.level, "active_skill_base_physical_damage_%_to_convert_to_"+strings.ToLower(element)) / 100
		v["Physical"] -= moved
		v[element] += moved
	}
	return v
}
