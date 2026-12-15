package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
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
	bonus := 0
	if clientmeta.HasTag(g.ID, "Melee") {
		bonus = int(r.Modifiers.Resolve("MeleeSkillLevel", nil).Base)
	}
	if !clientmeta.HasTag(g.ID, "Lightning") {
		if bonus == 0 {
			return g
		}
		return effectiveGem(g, r, bonus)
	}
	if clientmeta.HasTag(g.ID, "Spell") {
		bonus += int(r.Modifiers.Resolve("LightningSpellLevel", nil).Base)
	}
	for _, support := range group.Gems[1:] {
		rule, reason := c.supportRule(g.ID, support.ID, nil)
		if support.Enabled && reason == "" && rule.Effects["lightningLevel"] > 0 && rule.Costs[support.Level] > 0 {
			bonus += int(rule.Effects["lightningLevel"])
			break
		}
	}
	return effectiveGem(g, r, bonus)
}
func effectiveGem(g build.Gem, r *calculation.Result, bonus int) build.Gem {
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
		if active.ID == "Metadata/Items/Gem/SkillGemHeraldOfBlood" && spiritAvailable(r, i+1) && r.Stats["HeraldBloodMagnitude"] == 0 {
			applyBloodHerald(active, r)
			continue
		}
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
		r.Stats["ManaPerRemnant"] = remnantGain(aux.Modifiers, r.Modifiers, amount)
		if pct := aux.Modifiers.Resolve("Clarity", nil).Base; pct > 0 {
			r.Modifiers.Add("ManaRegenRate", modifier.Increase, pct, fmt.Sprintf("gem.%d.clarity", i+1))
		}
	}
}

// Сначала определяем общую стоимость с поддержками. Перенос в здоровье
// уменьшает расход маны, дополнительная стоимость кровью — нет.
func finalSkillCosts(r *calculation.Result) {
	mods, s := r.Modifiers, r.Stats
	general := mods.Resolve("CostEfficiency", nil).Increased
	efficiency := mods.Resolve("ManaCostEfficiency", nil).Increased + general
	convert := min(100, max(0, mods.Resolve("LifeInstead", nil).Base)) / 100
	blood := mods.Resolve("AdditionalLifeCost", nil).Known
	// Стоимость может измениться после обработки поддержек, в том числе
	// у группы без собственных поддержек. Пересчитываем от исходной цены.
	base, priced := s["BaseManaCost"]
	base += s["ArchmageCost"]
	if !priced {
		return
	}
	manaCost, skillCost := mods.Resolve("ManaCost", nil), mods.Resolve("SkillCost", nil)
	if s["ArchmageCost"] == 0 && efficiency == 0 && convert == 0 && !blood && !manaCost.Known && !skillCost.Known {
		return
	}
	if efficiency != 0 {
		s["ManaCostEfficiency"] = efficiency
	}
	if _, known := s["ManaCost"]; !known {
		return
	}
	amount := skillCost.Apply(manaCost.Apply(base, modifier.Exact), modifier.Exact)
	life := amount * convert
	if blood {
		life += amount
	}
	if life > 0 {
		s["LifeCost"] = mods.Resolve("SkillLifeCost", nil).Apply(life/max(.01, 1+general/100), modifier.Floor)
	}
	mana := max(0, amount*(1-convert)) / max(.01, 1+efficiency/100)
	s["ManaCost"] = math.Floor(math.Nextafter(mana, math.Inf(1)))
}

func applyArcaneEffect(mods modifier.List) {
	pct := mods.Resolve("ArcaneSurgeEffect", nil).Increased
	if pct == 0 {
		return
	}
	sources := map[string]bool{}
	for _, mod := range mods {
		if mod.Stat == "ArcaneSurge" {
			sources[mod.Source] = true
		}
	}
	for i, mod := range mods {
		if sources[mod.Source] && (mod.Stat == "Speed.spell" || mod.Stat == "ManaRegenRate") {
			mods[i].Value *= 1 + pct/100
		}
	}
}

func applyManaBonuses(r *calculation.Result) {
	mods := &r.Modifiers
	if pct := mods.Resolve("SpellPerMana", nil).Increased; pct > 0 {
		mods.Add("Damage.spell", modifier.Increase, pct*math.Floor(r.Stats["Mana"]/100), "attribute.Mana")
	}
	finalSkillCosts(r)
	if r.Stats["LifeCost"] > 0 {
		addPer(mods, "LifeSpellDamage", "Damage.spell", 1)
		addLifeCostDamage(r)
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

func shieldThresholds(r *calculation.Result) {
	mods, s := r.Modifiers, r.Stats
	es, life := s["EnergyShield"], s["Life"]
	if life <= 0 {
		return
	}
	base := life
	if v := mods.Resolve("StunBaseShield", nil); v.Known {
		base = es * v.Base / 100
	}
	if mods.Resolve("ManaThresholds", nil).Known {
		es = s["Mana"]
	}
	stun := base + es*mods.Resolve("ShieldToStun", nil).Base/100
	stun += s["Str"]*mods.Resolve("StunPerStrength", nil).Base + mods.Resolve("ItemArmour", nil).Base*mods.Resolve("StunFromItems", nil).Base/100
	s["StunThreshold"] = mods.Resolve("StunThreshold", nil).Apply(stun, modifier.Floor)
	if pct := s["ActionStunThresholdPct"]; pct != 0 {
		during := mods.Resolve("StunThreshold", nil)
		during.Increased += pct
		s["StunThresholdDuringAction"] = during.Apply(stun, modifier.Floor)
	}
	ailment := life/2 + s["Evasion"]*mods.Resolve("AilmentFromEvasion", nil).Base/100 + es*mods.Resolve("ShieldToAilment", nil).Base/100 + s["Dex"]*mods.Resolve("AilmentPerDexterity", nil).Base
	ailment = mods.Resolve("AilmentThreshold", nil).Apply(ailment, modifier.Exact)
	s["AilmentThreshold"] = math.Floor(ailment)
	freeze := mods.Resolve("FreezeThreshold", nil)
	extra := mods.Resolve("ShieldToFreeze", nil)
	if freeze.Known || extra.Known {
		freeze.Increased += mods.Resolve("ElementalAilmentThreshold", nil).Increased
		s["PlayerFreezeThreshold"] = freeze.Apply(ailment+es*extra.Base/100, modifier.Floor)
	}
	s["ReceivedShockPct"] = mods.Resolve("ShockReceived", nil).Apply(clientmeta.Ailments().ShockPct, modifier.Exact)
}
