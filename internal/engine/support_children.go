package engine

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

type supportEvent uint8

const (
	onAttackHit supportEvent = iota + 1
	onIgnitedHit
	onBleedApplied
	onArmourBroken
	onArmourConsumed
	onDismember
	onRing
	onWindActivation
	onPinnedHit
	onShieldBreak
	onFrozenKill
	onIgnitedKill
	onElectrocutedKill
	onManaCrit
	onChargeGift
	onShatter
	onPlague
	onRunicStun
	onRunicBreak
	onRunicSlam
	onGale
)

type childRule struct {
	event  supportEvent
	chance string
}

var childRules = map[string]childRule{
	"SupportFistOfKalguurPlayer":      {onRunicSlam, ""},
	"SupportConcussiveRunesPlayer":    {onRunicStun, ""},
	"SupportRuneforgedBladesPlayer":   {onRunicBreak, ""},
	"SupportDismemberPlayer":          {onDismember, "support_%_chance_trigger_flesh_chunks_on_slice"},
	"SupportDismemberPlayerTwo":       {onDismember, "support_%_chance_trigger_flesh_chunks_on_slice"},
	"SupportImpalingBladePlayer":      {onAttackHit, "support_%_chance_to_trigger_forward_sword_on_attack_hit"},
	"SupportImpalingBladePlayerTwo":   {onAttackHit, "support_%_chance_to_trigger_forward_sword_on_attack_hit"},
	"SupportImpalingBladePlayerThree": {onAttackHit, "support_%_chance_to_trigger_forward_sword_on_attack_hit"},
	"SupportVolcanicEruptionPlayer":   {onIgnitedHit, "support_volcanic_eruption_%_chance_to_trigger_vs_ignited_enemies"},
	"SupportGougePlayer":              {onBleedApplied, "support_%_chance_trigger_flesh_chunks_on_applying_bleed"},
	"SupportArmourExplosionPlayer":    {onArmourBroken, ""},
	"SupportArmourImplosionPlayer":    {onArmourConsumed, ""},
	"SupportFanTheFlamesPlayer":       {onIgnitedHit, ""},
	"SupportFanTheFlamesPlayerTwo":    {onIgnitedHit, ""},
}

type childAttack struct {
	ward                          float64
	kill                          *killEffect
	weightedAverage               bool
	pinned, qualify               bool
	shield, manaPct, manaConsumed float64
	projectiles, overlap          float64
	windChance                    float64
	event                         supportEvent
	chance, delay, casts          float64
	credit                        remainder
	stock                         useStock
	hit                           *damageGroup
}

func attackChain(id string) (clientmeta.Chain, clientmeta.Action, bool) {
	chains := clientmeta.Actions(id)
	if len(chains) != 1 || chains[0].Unused || len(chains[0].Root.Parts) != 1 {
		return clientmeta.Chain{}, clientmeta.Action{}, false
	}
	chain := chains[0]
	if _, ok := childRules[chain.Root.ID]; !ok {
		return chain, clientmeta.Action{}, false
	}
	for _, a := range chain.Linked {
		if a.Has("Attack") && len(a.Parts) == 1 {
			return chain, a, true
		}
	}
	return chain, clientmeta.Action{}, false
}

// Номер гнезда сохраняем только после проверки совместимости и семейства.
// Из группы не должны повторно выбираться выключенные камни и дубликаты.
func childSupport(r *calculation.Result, gems []build.Gem, slot int, source string) bool {
	if len(clientmeta.Attacks(gems[0].ID)) == 0 && r.Stats["LinkedLevel"] == 0 {
		return false
	}
	c, _, ok := attackChain(gems[slot].ID)
	if !ok {
		return false
	}
	r.Modifiers.Add("TriggeredSupportSlot", modifier.Base, float64(slot), source)
	if c.Root.Parts[0].Has("cannot_break_armour") {
		r.Modifiers.Add("ImplodeArmour", modifier.Base, 1, source)
	}
	return true
}

func (p *rotationPlan) prepareChildren(m build.Model, r *calculation.Result, storms bool) {
	for _, g := range p.groups {
		if g.triggerSource != nil {
			continue
		}
		owner := g.supportOwner()
		for _, mod := range g.damage.Mods {
			switch mod.Stat {
			case "OriginSlot":
				g.prepareOrigin(m, r, mod, storms)
				p.fight.initialShades(g)
			case "ChargeGiftSlot":
				p.prepareChargeGift(m, r, g, mod, storms)
			case "GemEventSlot":
				p.prepareGemEvent(m, r, owner, mod, storms)
			case "BurstSlot":
				p.prepareBurst(m, r, owner, mod, storms)
			case "TriggeredSupportSlot":
				p.prepareChild(m, r, g, mod, storms)
			}
		}
	}
}

func (p *rotationPlan) prepareChild(m build.Model, r *calculation.Result, g *damageGroup, mod modifier.Modifier, storms bool) {
	if storms || g.automatic || g.minion {
		warn(r, mod.Source, "Срабатывание поддержки этой группы требует обычной ротации атак.")
		return
	}
	gems := m.Groups[g.index-1].Gems
	child := g.newChild(gems, int(mod.Value), p.fight.gains.unique)
	if child == nil {
		warn(r, mod.Source, "Для срабатывания поддержки не хватает данных атаки, уровня или перезарядки.")
		return
	}
	if child.event == onRunicSlam && !prepareRunicSlam(r, g, mod.Source) {
		g.support.slam = nil
		return
	}
	if child.ward > 0 {
		p.describeRune(child, r, mod.Source)
	}
	p.addChild(g, child, r, mod.Source)
}

func (p *rotationPlan) addChild(g *damageGroup, child *childAttack, r *calculation.Result, source string) {
	g.children = append(g.children, child)
	if child.event == onIgnitedHit {
		p.fight.hazards.trackIgnition = true
		assumption(r, source+".burn", "Для огненной атаки проверяется поджог до попадания. Учитывается одна цель без перекрытия снарядов и распространения на соседей.")
	}
	if child.event == onDismember {
		assumption(r, source+".chunks", "После расчленения учитывается одно попадание по выбранной цели. Дополнительные снаряды по другим противникам в её урон не входят.")
	}
	if child.event == onBleedApplied {
		assumption(r, source+".fragment", "Осколок попадает в ту же цель по истечении времени до взрыва, если бой ещё продолжается.")
	}
	assumption(r, source+".trigger", "Уровень отдельной атаки поддержки принят равным уровню усиленного умения. Вероятности событий накапливаются до целого запуска. Удар не расходует время ручного применения.")
}

func (g *damageGroup) newChild(gems []build.Gem, slot int, unique bool) *childAttack {
	if slot <= 0 || slot >= len(gems) {
		return nil
	}
	c, a, ok := attackChain(gems[slot].ID)
	if !ok {
		return nil
	}
	s := g.damage.Stats
	level := cmp.Or(int(s["LinkedLevel"]), int(s["EffectiveGemLevel"]), gems[0].Level)
	part := a.Parts[0]
	if part.Damage[level] <= 0 || (!a.Has("NonWeaponAttack") && s["WeaponPhysicalMax"] <= 0) {
		return nil
	}
	return g.childFromAction(a, c.Root, level, gems[slot].Level, unique)
}

func (g *damageGroup) childFromAction(a, root clientmeta.Action, level, rank int, unique bool) *childAttack {
	rule := childRules[root.ID]
	part := a.Parts[0]
	hit := &damageGroup{index: g.index, id: a.ID, automatic: true, grantedAttack: true, life: g.life, mana: g.mana}
	hit.damage = childDamage(g.damage, a, level, unique)
	if g.armour.alternate.Stats != nil {
		hit.armour.alternate = childDamage(g.armour.alternate, a, level, unique)
	}
	v := &childAttack{hit: hit, event: rule.event, delay: part.Value(level, "base_skill_detonation_time") / 1000}
	if !v.prepareRune(a, level) {
		return nil
	}
	v.chance = rule.probability(root.Parts[0], rank, part, level)
	if rule.event == onDismember {
		v.windChance = root.Parts[0].Stats["support_%_chance_trigger_flesh_chunks_on_windblade_stack_hit"] / 100
	}
	if v.chance <= 0 || !v.prepareCooldown(a, level) {
		return nil
	}
	if v.event == onRunicSlam && !g.initRunicSlam(v, root.Parts[0], part) {
		return nil
	}
	return v
}

func (v *childAttack) prepareCooldown(a clientmeta.Action, level int) bool {
	if len(a.Cooldown) == 0 {
		return true
	}
	cd := a.Cooldown[level]
	rate := v.hit.damage.Mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact)
	if cd[0] <= 0 || cd[1] <= 0 || rate <= 0 {
		return false
	}
	v.stock.stock = cd[0]
	s := v.hit.damage.Stats
	s["StoredUses"] = float64(cd[0])
	s["Cooldown"] = float64(cd[1]) / 1000 / rate
	return true
}

// Масштаб, преобразование и свойства удара-источника не переносятся.
// Для NonWeaponAttack клиент задаёт собственный диапазон вместо оружия.
func childBase(d native.SkillDamage, a clientmeta.Action, level int, unique bool) native.SkillDamage {
	p := a.Parts[0]
	d.Mods = slices.DeleteFunc(slices.Clone(d.Mods), func(x modifier.Modifier) bool {
		if strings.HasPrefix(x.Source, "gem.") {
			return true
		}
		weapon := strings.HasPrefix(x.Source, "weapon.") || strings.HasPrefix(x.Source, "tree.hollowPalm")
		critical := x.Stat == "CritChance" && x.Kind == modifier.Base && strings.HasSuffix(x.Source, ".critical")
		return a.Has("NonWeaponAttack") && (weapon || critical)
	})
	if a.Has("NonWeaponAttack") {
		setNonWeaponBase(&d, a, level)
	}
	d.Mods.Add("AddedMin.fire", modifier.Base, p.Value(level, "main_hand_weapon_minimum_fire_damage"), a.ID)
	d.Mods.Add("AddedMax.fire", modifier.Base, p.Value(level, "main_hand_weapon_maximum_fire_damage"), a.ID)
	if n := p.Value(level, "inflict_impale_X_times_on_hit"); n > 0 {
		d.Mods.Add("SupportImpales", modifier.Base, n, a.ID)
	}
	if p.Has("never_ignite") {
		d.Mods.Add("CannotIgnite", modifier.Base, 1, a.ID)
	}
	if unique {
		d.Mods.Add("Damage", modifier.More, p.Value(level, "active_skill_damage_+%_final_vs_unique_enemies"), a.ID)
	}
	return d
}

func setNonWeaponBase(d *native.SkillDamage, a clientmeta.Action, level int) {
	p := a.Parts[0]
	chance, ok := d.Stats["HitChance"]
	if !ok {
		chance = 100
	}
	d.Stats = map[string]float64{"HitChance": chance}
	// У Статического шока есть собственная база, у Скачущего
	// напряжения остаются только внешние прибавки к урону атак.
	d.Mods.Add("AddedMin.lightning", modifier.Base, p.Value(level, "main_hand_weapon_minimum_lightning_damage"), a.ID)
	d.Mods.Add("AddedMax.lightning", modifier.Base, p.Value(level, "main_hand_weapon_maximum_lightning_damage"), a.ID)
	d.Mods.Add("CritChance", modifier.Base, p.Critical[level]/100, a.ID)
}

func childDamage(d native.SkillDamage, a clientmeta.Action, level int, unique bool) native.SkillDamage {
	return partDamage(childBase(d, a, level, unique), a, level)
}

func partDamage(d native.SkillDamage, a clientmeta.Action, level int) native.SkillDamage {
	p := a.Parts[0]
	coefficient := p.Damage[level]
	var base float64
	if a.ID == "WolfPouncePlayer" || a.ID == "BladePlungePlayer" {
		base, coefficient = coefficient, 10000
	}
	values := (linkedHit{}).attackRanges(d, p, base)
	crit, bonus := native.CriticalStats(d.Mods, childScope(a, "physical"))
	if !d.Mods.Resolve("CritChanceFinal", nil).Known {
		crit = rules.Number("confirmed_crit", crit, d.Stats["HitChance"])
	}
	mult := rules.Number("linked_factor", coefficient, crit, bonus)
	s := map[string]float64{"HitChance": d.Stats["HitChance"], "CritChance": crit, "CritBonus": bonus, "SupportLevel": float64(level)}
	for _, element := range damageElements {
		mods := d.Mods.Resolve("Damage", childScope(a, strings.ToLower(element)))
		value := max(0, mods.Apply(values[element], modifier.Exact)) * mult
		s[element+"Average"] = value
		s["AverageDamage"] += value
	}
	s["HitDPS"] = s["AverageDamage"] * s["HitChance"] / 100
	return native.SkillDamage{Target: singleTarget(d.Target), Mods: d.Mods, Stats: s}
}

func singleTarget(t native.Target) native.Target { t.HitsPerUse = 1; return t }

func childScope(a clientmeta.Action, element string) modifier.Scope {
	scope := native.HitScope("melee", element)
	scope["melee"] = a.Has("Melee")
	scope["meleePhysical"] = scope["melee"] && element == "physical"
	scope["projectile"] = a.Has("Projectile")
	scope["attackArea"], scope["area"] = a.Has("Area"), a.Has("Area")
	return scope
}

func (p *rotationPlan) finishChildren(r *calculation.Result) {
	for _, g := range p.supportGroups() {
		for _, v := range g.children {
			hit := v.hit
			v.report(r.Stats, g.index)
			if v.event == onShatter && len(v.kill.zones) > 0 {
				v.finishVortex(p.fight.seconds, r.Stats)
				p.groups = append(p.groups, hit)
				continue
			}
			if hit.strikes == 0 {
				continue
			}

			hit.rate = hit.strikes / p.fight.seconds
			prior := hit.fireSum / hit.strikes
			hit.damage.PriorFlammability = &prior
			p.groups = append(p.groups, hit)
		}
	}
}

func (rule childRule) probability(root clientmeta.Part, rank int, hit clientmeta.Part, level int) float64 {
	if rule.chance != "" {
		return root.Value(rank, rule.chance) / 100
	}
	if rule.event == onArmourBroken {
		return hit.Value(level, "trigger_on_armour_break_%_chance") / 100
	}
	return 1
}

func (v *childAttack) report(s map[string]float64, index int) {
	hit := v.hit
	prefix := fmt.Sprintf("Group%d%s", index, hit.id)

	if v.ward > 0 {
		s[prefix+"WardCost"] = v.ward
		s[prefix+"WardSpent"] = v.casts * v.ward
	}
	if hit.dot != nil {
		s[prefix+"GroundSeconds"] = hit.dot.seconds
		s[prefix+"GroundDamage"] = hit.damage.OngoingDPS() * hit.dot.seconds
	}
	s[prefix+"Level"] = hit.damage.Stats["SupportLevel"]
	s[prefix+"Triggers"] = v.casts
	s[prefix+"Strikes"] = hit.strikes
	s[prefix+"Cooldown"] = hit.damage.Stats["Cooldown"]
	s[prefix+"Average"] = hit.damage.Stats["AverageDamage"]
	if v.manaPct > 0 {
		s[prefix+"ManaConsumed"] = v.manaConsumed
	}
	if (v.manaPct > 0 || v.event == onWindActivation || v.weightedAverage) && hit.strikes > 0 {
		s[prefix+"Average"] *= hit.weight / hit.strikes
	}
	if hit.strikes > 0 {
		s[prefix+"FirstHitSeconds"] = hit.firstHit
		s[prefix+"LastHitSeconds"] = hit.lastHit
	}
}
