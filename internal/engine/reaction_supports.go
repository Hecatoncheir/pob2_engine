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

const (
	groundingRodID  = "SupportGroundingRodPlayer"
	deadlyResolveID = "SupportDeadlyResolvePlayer"
)

func (f *fight) prepareReaction(m build.Model, r *calculation.Result, g *damageGroup, c clientmeta.Chain, level int, source string) {
	a, ok := linkedEventAction(c, true)
	if !ok || a.Parts[0].Damage[level] <= 0 {
		warn(r, source, "В таблице GGG нет урона ответного удара этого уровня.")
		return
	}
	if c.Root.ID == groundingRodID {
		g.prepareGroundingRod(r, a, level, source)
		return
	}
	f.prepareResolve(m, r, g, c.Root.Parts[0], a, level, source)
}

func (g *damageGroup) prepareGroundingRod(r *calculation.Result, a clientmeta.Action, level int, source string) {
	v := triggeredPart(g, a, level, "Lightning", 0)
	if a.ID != "TriggeredLightningBurstPlayer" || !v.prepareCooldown(a, level) || v.hit.damage.Stats["AverageDamage"] <= 0 {
		warn(r, source, "Для Вспышки молнии требуется урон оружия и перезарядка действия.")
		return
	}
	g.grounding = v
	g.children = append(g.children, v)
	assumption(r, source, "Стержень появляется при электризации этой атакой. Для вспышки нужен следующий цепной разряд по той же цели до окончания электризации.")
}

// Стержень принадлежит только тому умению, которое завершило накопление.
// Для нового периода электризации предыдущий источник больше не подходит.
func (f *fight) attachGroundingRod(g *damageGroup) {
	f.gems.grounding = nil
	if g != nil && g.triggerGroup().grounding != nil {
		f.gems.grounding = g.triggerGroup().grounding
		f.gems.add("GroundingRodsApplied", 1)
	}
}

func (f *fight) groundingBeam(g *damageGroup) {
	rod := f.gems.grounding
	if rod == nil || f.hazards.electric.expires <= f.now || !g.chainingBeam() {
		return
	}
	rod.tryLaunch(f, g.damage.ExpectedHits())
}

func (g *damageGroup) chainingBeam() bool {
	chains := clientmeta.Actions(g.id)
	if len(chains) != 1 {
		return false
	}
	parts := chains[0].Root.Parts
	i := max(0, g.variant-1)
	return i < len(parts) && parts[i].Has("is_source_of_chaining_lightning_damage")
}

type deadlyResolve struct {
	hit                                      *childAttack
	stages                                   timedStacks
	interval, duration, cooldown, armourStep float64
	next, until, ready                       float64
	limit                                    int
	inRange                                  bool
}

func (f *fight) prepareResolve(m build.Model, r *calculation.Result, g *damageGroup, root clientmeta.Part, a clientmeta.Action, level int, source string) {
	p := a.Parts[0]
	v := &deadlyResolve{
		interval:   root.Stats["gain_dangerous_resolve_stack_per_X_ms_channeling"] / 1000,
		duration:   root.Stats["dangerous_resolve_stack_duration_ms"] / 1000,
		cooldown:   root.Stats["dangerous_resolve_explosion_cooldown_ms"] / 1000,
		limit:      int(root.Stats["maximum_dangerous_resolve_stacks"]),
		armourStep: p.Value(level, "dangerous_resolve_attack_damage_+1%_final_per_X_armour"),
		inRange:    configured(m, "enemyDistance", 0)*10 <= p.Stats["active_skill_base_area_of_effect_radius"],
	}
	if !v.valid(p, level) {
		warn(r, source, "В таблице GGG не хватает параметров стадий или ответного удара Смертоносной решимости.")
		return
	}
	d := resolveDamage(m, g.damage, a, level)
	d.Stats["Cooldown"] = v.cooldown
	v.hit = &childAttack{hit: &damageGroup{id: a.ID, index: g.index, damage: d, automatic: true, grantedAttack: true}, weightedAverage: true}
	g.resolve = v
	g.children = append(g.children, v.hit)
	f.gems.resolves = append(f.gems.resolves, v)
	assumption(r, source, "Последовательные оплаченные такты считаются непрерывным поддержанием. Стадии истекают по отдельности. Выбранная цель наносит заданные входящие удары и находится по направлению ответного взмаха.")
}

func (v *deadlyResolve) valid(p clientmeta.Part, level int) bool {
	return p.ID == "TriggeredDeadlyResolvePlayer" && p.Stats["dangerous_resolve_explosion_on_receive_hit_chance_%"] == 100 &&
		p.Value(level, "main_hand_weapon_minimum_physical_damage") > 0 && v.interval > 0 && v.duration > 0 && v.cooldown > 0 && v.limit > 0 && v.armourStep > 0
}

func resolveDamage(m build.Model, base native.SkillDamage, a clientmeta.Action, level int) native.SkillDamage {
	p := a.Parts[0]
	d := childBase(base, a, level, false)
	d.Mods = slices.DeleteFunc(d.Mods, func(x modifier.Modifier) bool {
		return strings.HasSuffix(x.Source, ".weaponLocal") || x.Stat == "CritChance" && x.Kind == modifier.Base && strings.HasSuffix(x.Source, ".critical")
	})
	// GrantedEffectStatSetsPerLevel, поле 24, сборка 27615557.
	// У безоружного удара 500 сотых процента на всех 40 уровнях.
	d.Mods.Add("CritChance", modifier.Base, 5, p.ID)
	d.Stats["WeaponPhysicalMin"] = p.Value(level, "main_hand_weapon_minimum_physical_damage")
	d.Stats["WeaponPhysicalMax"] = p.Value(level, "main_hand_weapon_maximum_physical_damage")
	d.Stats["HitChance"] = resolveAccuracy(m, base.Stats, d.Mods)
	return partDamage(d, a, level)
}

func resolveAccuracy(m build.Model, s map[string]float64, mods modifier.List) float64 {
	if m.Config["hitChance"].Value != "" {
		return min(100, max(0, configured(m, "hitChance", 0)))
	}
	if mods.Resolve("AlwaysHit", nil).Known {
		return 100
	}
	e := native.Encounter{Conditions: native.Conditions{"enemyPinned": m.Config["enemyPinned"].Value == "true"}, Distance: configured(m, "enemyDistance", 0)}
	if chance := mods.Resolve("HitChance", nil); chance.Known {
		e.HitChance = &chance.Base
	}
	return e.AttackChance(map[string]float64{"Accuracy": s["Accuracy"], "EnemyEvasion": s["EnemyEvasion"]}, mods)
}

func (g *damageGroup) channelResolve(now, cast float64) {
	v := g.resolve
	if v == nil {
		return
	}
	if v.next == 0 || now > v.until+timeEpsilon {
		v.next = now + v.interval
	}
	if held := max(g.damage.Stats["ChannelHeldSeconds"], g.damage.Stats["KineticHoldSeconds"]); held > 0 {
		cast = min(held, cast)
	}
	v.until = now + cast
}

func (t *gemTimeline) advanceResolve(now float64) {
	for _, v := range t.resolves {
		for v.next > 0 && v.next <= min(now, v.until)+timeEpsilon {
			v.stages.apply(v.next, v.duration, v.limit)
			t.add("DeadlyResolveStagesGained", 1)
			v.next += v.interval
		}
		v.stages.advance(now)
		t.stats["DeadlyResolvePeakStages"] = max(t.stats["DeadlyResolvePeakStages"], float64(v.stages.peak))
	}
}

func (f *fight) resolveRetaliation(armour float64) {
	for _, v := range f.gems.resolves {
		if len(v.stages.ends) == 0 || f.now+timeEpsilon < v.ready {
			continue
		}
		v.stages.ends = v.stages.ends[1:]
		v.ready = f.now + v.cooldown
		v.hit.casts++
		f.gems.add("DeadlyResolveStagesSpent", 1)
		if !v.inRange {
			continue
		}
		// GemStatDescriptions ограничивает прибавку от брони значением 200%.
		more := min(200, math.Floor(max(0, armour)/v.armourStep))
		f.gems.stats["DeadlyResolveArmourMorePct"] = more
		f.extraStrike(v.hit.hit, 1+more/100)
	}
}
