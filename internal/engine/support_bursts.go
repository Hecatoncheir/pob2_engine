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

type burstRule struct {
	id, element, stat string
	event             supportEvent
}

var bursts = map[string]burstRule{
	"SupportLundarasGalePlayer":   {"TriggeredLundarasGalePlayer", "Physical", "spell_minimum_base_physical_damage", onGale},
	"SupportFrozenVortexPlayer":   {"TriggeredFrozenVortexPlayer", "Cold", "frozen_overkill_damage_%_dealt_per_second_as_icy_vortex", onShatter},
	"SupportBurstingPlaguePlayer": {"PlagueBurstPlayer", "Physical", "plague_burst_%_stored_value_to_deal_as_physical_damage", onPlague},
	"SupportManaFlarePlayer":      {"TriggeredManaFlarePlayer", "Fire", "support_mana_flare_%_of_current_mana_consumed", onManaCrit},
	"SupportFieryDeathPlayer":     {"TriggeredFieryDeathPlayer", "Fire", "corpse_explosion_monster_life_%", onIgnitedKill},
	"SupportFrozenSpitePlayer":    {"TriggeredSupportFrozenSpiteIceFragmentPlayer", "Cold", "ice_fragments_%_enemy_maximum_life_dealt_as_secondary_cold_damage", onFrozenKill},
	"SupportEonyrsThunderPlayer":  {"TriggeredLightningDetonateDeadPlayer", "Lightning", "skill_specific_stat_description_mode", onElectrocutedKill},
	"SupportSoulbreakerPlayer":    {"TriggeredSoulbreakerPlayer", "Chaos", "support_soulbreaker_%_enemy_energy_shield_dealt_as_chaos_damage", onShieldBreak},
	"SupportBoneSpirePlayer":      {"TriggeredBoneSpirePlayer", "Physical", "spell_minimum_base_physical_damage", onPinnedHit},
}

func burstChain(active, id string) (burstRule, clientmeta.Chain, clientmeta.Action, bool) {
	c := clientmeta.Actions(id)
	if len(c) != 1 || c[0].Unused || len(c[0].Root.Parts) != 1 {
		return burstRule{}, clientmeta.Chain{}, clientmeta.Action{}, false
	}
	rule, ok := bursts[c[0].Root.ID]
	if ok && rule.event == onManaCrit && supportUsesAttack(active) {
		rule.id = "TriggeredManaFlareAttackPlayer"
	}
	for _, a := range c[0].Linked {
		if ok && a.ID == rule.id && len(a.Parts) == 1 && a.Parts[0].Value(1, rule.stat) > 0 {
			return rule, c[0], a, true
		}
	}
	return rule, c[0], clientmeta.Action{}, false
}

func (a supportAction) burstSlot(active, id string, slot int) bool {
	rule, _, _, ok := burstChain(active, id)
	if !ok {
		return false
	}
	switch rule.event {
	case onPinnedHit:
		flat("CannotPin")(a, 1)
	case onElectrocutedKill:
		flat("CanElectrocute")(a, 1)
		flat("CannotShock")(a, 1)
	}
	flat("BurstSlot")(a, float64(slot))
	return true
}

func (p *rotationPlan) prepareBurst(m build.Model, r *calculation.Result, g *damageGroup, mod modifier.Modifier, storms bool) {
	if storms || g.minion || g.automatic {
		warn(r, mod.Source, "Срабатывание этой поддержки доступно для самостоятельно применяемых умений.")
		return
	}
	gems := m.Groups[g.index-1].Gems
	rule, c, a, ok := burstChain(g.id, gems[int(mod.Value)].ID)
	if !ok {
		warn(r, mod.Source, "Не удалось сопоставить действие поддержки с таблицей клиента.")
		return
	}
	level := g.triggerLevel(gems[0].Level)
	if rule.event == onGale {
		g.prepareGale(m, r, mod.Source, c.Root, a, level)
		return
	}
	part := a.Parts[0]
	if len(part.Base) == 0 {
		level = 1
	}
	v := &childAttack{event: rule.event, chance: 1, delay: (part.Stats["base_skill_detonation_time"] + part.Stats["explosion_delay_ms"]) / 1000}
	if v.event == onShatter || v.event == onPlague {
		v.prepareKill(m, r, g, a, c.Root.Parts[0], mod.Source)
		return
	}
	base := rule.prepare(v, m, r, part, c.Root.Parts[0], level, mod.Source)
	hit := &damageGroup{id: a.ID, index: g.index, automatic: true, grantedAttack: true}
	hit.damage = rule.damage(g.damage, part, level, base)
	v.hit = hit
	if !v.prepareCooldown(a, level) {
		warn(r, mod.Source, "Не найдена перезарядка действия поддержки.")
		return
	}
	g.children = append(g.children, v)
}

func (rule burstRule) prepare(v *childAttack, m build.Model, r *calculation.Result, p, root clientmeta.Part, level int, source string) float64 {
	pct := p.Value(level, rule.stat) / 100
	switch rule.event {
	case onManaCrit:
		v.manaPct = pct
		assumption(r, source, "Вспышка маны потребляет долю текущего запаса в момент критического попадания. Доли вероятности накапливаются до срабатывания вне перезарядки.")
		return 1
	case onShieldBreak:
		v.shield = math.Max(r.Stats["EnemyEnergyShield"], configured(m, "enemyEnergyShield", 0))
		assumption(r, source, "Учитывается первое пробитие энергетического щита прямыми попаданиями. Восстановление щита противника не моделируется.")
		return pct * v.shield
	case onPinnedHit:
		v.pinned = m.Config["enemyPinned"].Value == "true"
		assumption(r, source, "Начальное пригвождение расходуется один раз при попадании. Новое пригвождение от усиленного умения невозможно.")
		return (p.Value(level, rule.stat) + p.Value(level, "spell_maximum_base_physical_damage")) / 2
	}
	if rule.event == onIgnitedKill {
		v.chance = root.Stats["chance_to_trigger_fiery_death_on_ignited_enemy_death_%"] / 100
	}
	v.qualify = rule.qualifies(m)
	life := configured(m, "corpseLife", 0)
	if v.qualify && configured(m, "baseKills", 0) > 0 && life <= 0 {
		missing(r, "corpseLife", "Для взрыва укажите здоровье погибшего врага.")
	}
	if configured(m, "supportKillDistance", 0) > p.Stats["active_skill_base_area_of_effect_radius"]/10 {
		v.qualify = false
	}
	assumption(r, source, "Укажите число убийств и здоровье погибшего врага. Состояние врага перед смертью задаётся в условиях боя. Учитывается одно перекрытие взрыва с целью.")
	return pct * life
}

func (rule burstRule) qualifies(m build.Model) bool {
	key := map[supportEvent]string{onFrozenKill: "enemyFrozen", onIgnitedKill: "enemyIgnited", onElectrocutedKill: "enemyElectrocuted"}[rule.event]
	return key != "" && m.Config[key].Value == "true"
}

func (rule burstRule) damage(d native.SkillDamage, p clientmeta.Part, level int, base float64) native.SkillDamage {
	kind := "secondary"
	if rule.event == onPinnedHit || rule.event == onManaCrit || rule.event == onShieldBreak {
		kind = "spell"
	}
	return triggeredDamage(d, p, level, base, rule.element, kind)
}
func triggeredDamage(d native.SkillDamage, p clientmeta.Part, level int, base float64, element, kind string) native.SkillDamage {
	// Используем параметры самого срабатывания. Урон и базовый критический
	// шанс основной атаки не переносятся на заклинание или вторичный взрыв.
	mods := slices.DeleteFunc(slices.Clone(d.Mods), func(m modifier.Modifier) bool {
		return strings.HasPrefix(m.Source, "gem.") || m.Stat == "CritChance" && m.Kind == modifier.Base && strings.HasSuffix(m.Source, ".critical")
	})
	scope := native.HitScope(kind, strings.ToLower(element))
	scope["area"] = !p.Has("base_is_projectile")
	scope["projectile"] = p.Has("base_is_projectile")
	mods.Add("CritChance", modifier.Base, p.Critical[level]/100, p.ID)
	if p.Has("never_freeze") {
		mods.Add("CannotFreeze", modifier.Base, 1, p.ID)
	}
	if p.Has("cannot_electrocute") {
		mods.Add("CannotElectrocute", modifier.Base, 1, p.ID)
	}
	crit, bonus := native.CriticalStats(mods, scope)
	average := mods.Resolve("Damage", scope).Apply(base, modifier.Exact) * (1 + crit*bonus/10000)
	s := map[string]float64{"HitChance": 100, "CritChance": crit, "CritBonus": bonus, "SupportLevel": float64(level), "AverageDamage": average, element + "Average": average, "HitDPS": average}
	return native.SkillDamage{Target: singleTarget(d.Target), Mods: mods, Stats: s}
}

func (v *childAttack) flare(f *fight) float64 {
	if v.manaPct == 0 {
		return 1
	}
	before := f.mana.current
	amount := math.Floor(before * v.manaPct)
	f.mana.current -= amount
	f.mana.lost += amount
	v.manaConsumed += amount
	f.air.crossing(before, f.mana.current, f.now)
	return amount
}
