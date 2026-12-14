package engine

import (
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const (
	arcID      = "Metadata/Items/Gems/SkillGemArc"
	orbID      = "Metadata/Items/Gems/SkillGemOrbOfStorms"
	rainID     = "Metadata/Items/Gems/SkillGemThunderstorm"
	stormID    = "Metadata/Items/Gem/SkillGemAscendancyElementalStorm"
	boltID     = "Metadata/Items/Gem/SkillGemUniqueBreachLightningBolt"
	remnantsID = "Metadata/Items/Gem/SkillGemManaRemnants"
	blinkID    = "Metadata/Items/Gem/SkillGemBlink"
)

func (c *Calculator) lightningLevel(group build.Group, r *calculation.Result) build.Gem {
	g := group.Gems[0]
	if !clientmeta.HasTag(g.ID, "Lightning") {
		return g
	}
	bonus := 0
	if clientmeta.HasTag(g.ID, "Spell") {
		bonus = int(r.Modifiers.Resolve("LightningSpellLevel", nil).Base)
	}
	for _, support := range group.Gems[1:] {
		rule, reason := c.supportRule(g.ID, support.ID, nil)
		if support.Enabled && reason == "" && rule.Effects["lightningLevel"] > 0 && rule.Costs[support.Level] > 0 {
			bonus += int(rule.Effects["lightningLevel"])
			break
		}
	}
	if bonus != 0 && g.Level+bonus > 40 {
		warn(r, "gem.level", "Итоговый уровень выше 40. В таблицах клиента нет такого уровня.")
	}
	g.Level += bonus
	r.Stats["EffectiveGemLevel"] = float64(g.Level)
	return g
}

// Постоянное умение не занимает время действий. Резерв проверяется в addResources.
func (c *Calculator) persistentSkills(m build.Model, r *calculation.Result) {
	if r.Stats["SpiritReservationDeficit"] > 0 {
		return
	}
	for i, group := range m.Groups {
		if !group.Enabled || len(group.Gems) == 0 || !group.Gems[0].Enabled {
			continue
		}
		active := group.Gems[0]
		if active.ID == arcticID {
			aux := calculation.Result{Stats: map[string]float64{}}
			c.addSupports(&aux, i+1, group.Gems, false)
			if pct := aux.Modifiers.Resolve("Clarity", nil).Base; pct > 0 {
				r.Modifiers.Add("ManaRegenRate", modifier.Increase, pct, fmt.Sprintf("gem.%d.clarity", i+1))
			}
			continue
		}
		if active.ID == blinkID {
			speed := r.Modifiers.Resolve("CooldownRecovery", nil)
			speed.Increased += float64(active.Quality) * .5
			if rate := speed.Apply(1, modifier.Exact); rate > 0 {
				r.Stats["BlinkCooldown"] = clientmeta.BlinkCooldown(active.Level) / rate
			}
			continue
		}
		if active.ID != remnantsID || r.Stats["ManaPerRemnant"] > 0 {
			continue
		}
		aux := calculation.Result{Stats: map[string]float64{}}
		c.addSupports(&aux, i+1, group.Gems, false)
		amount := clientmeta.RemnantMana(active.Level)
		if amount == 0 {
			continue
		}
		amount += 2 * float64(active.Quality)
		r.Stats["ManaPerRemnant"] = aux.Modifiers.Resolve("RemnantEffect", nil).Apply(amount, modifier.Floor)
		if pct := aux.Modifiers.Resolve("Clarity", nil).Base; pct > 0 {
			r.Modifiers.Add("ManaRegenRate", modifier.Increase, pct, fmt.Sprintf("gem.%d.clarity", i+1))
		}
	}
}

func applyManaBonuses(r *calculation.Result) {
	mods := &r.Modifiers
	if pct := mods.Resolve("SpellPerMana", nil).Increased; pct > 0 {
		mods.Add("Damage.spell", modifier.Increase, pct*math.Floor(r.Stats["Mana"]/100), "attribute.Mana")
	}
	if efficiency := mods.Resolve("ManaCostEfficiency", nil).Increased; efficiency != 0 {
		r.Stats["ManaCostEfficiency"] = efficiency
		if _, ok := r.Stats["ManaCost"]; ok {
			amount := mods.Resolve("ManaCost", nil).Apply(r.Stats["BaseManaCost"], modifier.Exact)
			amount = mods.Resolve("SkillCost", nil).Apply(amount, modifier.Exact)
			amount *= 1 - mods.Resolve("LifeInstead", nil).Base/100
			r.Stats["ManaCost"] = math.Floor(math.Nextafter(max(0, amount)/(1+efficiency/100), math.Inf(1)))
		}
	}
	if mods.Resolve("ArcaneSurge", nil).Known {
		r.Stats["ArcaneSurge"] = 1
	}
	if v := mods.Resolve("ShockKillES", nil).Base; v > 0 {
		r.Stats["ESPerShockedKill"] = r.Stats["EnergyShield"] * v / 100
	}
	if v := mods.Resolve("SkillArea", nil); v.Known {
		r.Stats["AreaIncreasePct"] = v.Apply(100, modifier.Exact) - 100
	}
	if v := mods.Resolve("ProjectileSpeed", nil); v.Known {
		r.Stats["ProjectileSpeedPct"] = v.Apply(100, modifier.Exact) - 100
	}
}

// Каждая прибавка берёт исходный диапазон до модификаторов. Прибавки
// одновременно рассчитываются из исходного урона и не усиливают друг друга.
func spellWithExtra(r *calculation.Result, kind, element string) (*native.Damage, error) {
	mods := r.Modifiers
	lightning := mods.Resolve("ExtraLightning", nil).Base
	cold := mods.Resolve("LightningAsCold", nil).Base
	if element != "lightning" {
		cold = 0
	}
	if lightning == 0 && cold == 0 {
		return native.Estimate(kind, element, mods)
	}
	base, err := native.Estimate(kind, element, mods)
	if err != nil {
		return nil, err
	}
	r.Stats[damageMetric(element)] = base.Average
	r.Stats["ExtraLightningPct"], r.Stats["LightningAsColdPct"] = lightning, cold
	scope := modifier.Scope{element: true}
	raw := (mods.Resolve("DamageMin", scope).Base + mods.Resolve("DamageMax", scope).Base) / 2
	for _, part := range []struct {
		name string
		pct  float64
	}{{"lightning", lightning}, {"cold", cold}} {
		if part.pct == 0 {
			continue
		}
		amount := mods.Resolve("Damage", native.HitScope(kind, part.name)).Apply(raw*part.pct/100, modifier.Exact)
		avg := amount * (rules.Number("critical_factor", base.CritChance, base.CritBonus))
		r.Stats[damageMetric(part.name)] += avg
		base.Average += avg
	}
	return base, nil
}

func shieldThresholds(r *calculation.Result) {
	mods, s := r.Modifiers, r.Stats
	es, life := s["EnergyShield"], s["Life"]
	if life <= 0 {
		return
	}
	stun := life + es*mods.Resolve("ShieldToStun", nil).Base/100
	s["StunThreshold"] = mods.Resolve("StunThreshold", nil).Apply(stun, modifier.Floor)
	s["AilmentThreshold"] = math.Floor(life/2 + es*mods.Resolve("ShieldToAilment", nil).Base/100)
	s["ReceivedShockPct"] = mods.Resolve("ShockReceived", nil).Apply(clientmeta.Ailments().ShockPct, modifier.Exact)
}
