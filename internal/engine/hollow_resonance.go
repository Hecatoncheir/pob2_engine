package engine

import (
	"fmt"
	"maps"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const hollowResonance = "HollowResonancePlayer"
const hollowResonanceGem = "Metadata/Items/Gem/SkillGemAscendancyHollowResonance"

func hollowWeapon(r *calculation.Result, w equipment, gem build.Gem, a clientmeta.Action, source string) bool {
	if w.unverified || w.weapon == nil || !isMeleeBase(w.definition.ID) {
		missing(r, source, "Для Полого резонанса требуется оружие ближнего боя в основной руке. Талисман не подходит.")
		return false
	}
	s := r.Stats
	s["WeaponPhysicalMin"], s["WeaponPhysicalMax"] = w.weapon.Min, w.weapon.Max
	s["AttackDamagePct"] = a.Parts[0].Damage[gem.Level] / 100
	addCritical(r, w.weapon.Crit, source)
	basicLocalDamage(r, false)
	key := "active_skill_hit_damage_stun_multiplier_+%_final"
	stun := a.Parts[0].Value(gem.Level, key) + a.QualityBonus(gem.Quality, key)
	r.Modifiers.Add("StunBuildup", modifier.More, stun, source)
	return true
}

type hollowBell struct {
	hit           *damageGroup
	stock         useStock
	credit        remainder
	chance, reach float64
	distance      float64
	blocked, away float64
}

func (p *rotationPlan) prepareHollowBell(m build.Model, r *calculation.Result, v *grantedClock) {
	bell := &p.fight.hollowBell
	if bell.hit != nil {
		warn(r, "rotation.hollow", "Полый резонанс уже включён в другой группе. Используется первый колокол.")
		return
	}
	g := v.hit
	area := g.damage.Mods.Resolve("SkillArea", nil)
	area.Increased += g.damage.Mods.Resolve("AttackArea", nil).Increased
	bell.hit, bell.stock = g, v.stock
	bell.chance = v.part.value("chance_to_trigger_carried_spectral_bell_shockwave_on_crit_%") / 100
	bell.reach = v.part.value("active_skill_base_area_of_effect_radius") / 10 * math.Sqrt(max(0, area.Apply(1, modifier.Exact)))
	bell.distance = configured(m, "enemyDistance", 0)
	s := r.Stats
	key := fmt.Sprintf("Group%dHollow", g.index)
	s[fmt.Sprintf("Group%dLevel", g.index)] = float64(v.part.level)
	s[key+"Average"] = g.damage.Stats["AverageDamage"]
	s[key+"Cooldown"] = g.damage.Stats["Cooldown"]
	s[key+"StoredUses"] = g.damage.Stats["StoredUses"]
	s[key+"RadiusMetres"] = bell.reach
	s[key+"StunMultiplier"] = g.damage.Mods.Resolve("StunBuildup", nil).Apply(1, modifier.Exact)
	p.groups = append(p.groups, g)
}

func (b *hollowBell) consume(now float64, source *damageGroup, criticalHits float64) int {
	if b.hit == nil || source.id == hollowResonanceGem || source.minion || source.link != nil {
		return 0
	}
	n := b.credit.take(criticalHits * b.chance)
	if n <= 0 {
		return 0
	}
	s := b.hit.damage.Stats
	b.stock.refill(now, s)
	ready := min(int(n), b.stock.stock)
	b.blocked += n - float64(ready)
	for range ready {
		b.stock.take(now, s)
	}
	return ready
}

func (b *hollowBell) reachesTarget(uses int) bool {
	if b.distance <= b.reach+timeEpsilon {
		return true
	}
	b.away += float64(uses)
	return false
}

func (b hollowBell) report(out map[string]float64) {
	if b.hit == nil {
		return
	}
	prefix := fmt.Sprintf("Group%dHollow", b.hit.index)
	out[prefix+"CooldownBlocked"] = b.blocked
	out[prefix+"OutsideRadius"] = b.away
}

func (f *fight) ringHollowBell(g *damageGroup) {
	b := &f.hollowBell
	if b.hit == nil {
		return
	}
	criticalHits := g.damage.ExpectedHits() * g.damage.Stats["CritChance"] / 100
	uses := b.consume(f.now, g, criticalHits)
	b.hit.uses += float64(uses)
	if !b.reachesTarget(uses) {
		return
	}
	for range uses {
		f.extraStrike(b.hit, 1)
	}
}

func (b *stormRun) ringHollowBell(source *stormSkill, shock, exposure float64) {
	bell := &b.f.hollowBell
	if bell.hit == nil || source.damageGroup == nil {
		return
	}
	uses := bell.consume(b.f.now, source.damageGroup, 1)
	if uses == 0 {
		return
	}
	hit := bell.hit
	prefix := fmt.Sprintf("Group%d", hit.index)
	b.out[prefix+"Uses"] += float64(uses)
	if !bell.reachesTarget(uses) {
		return
	}
	d := hit.damage
	d.Target.Shocked = false
	if exposure > d.Target.ExposurePct {
		d.Target.Resist = maps.Clone(d.Target.Resist)
		d.Target.Resist["Lightning"] -= exposure - d.Target.ExposurePct
	}
	var parts native.HitParts
	parts.AddScaled(d.DirectParts(), 1+shock/100)
	total := parts.Total()
	if e := b.f.record(hit, "trigger", 1, total); e != nil {
		e.TrialDamage = map[string]float64{}
		parts.ByType(func(element string, amount float64) bool {
			e.TrialDamage[element] = amount
			return true
		})
	}
	b.trackDamage(total)
	b.out[prefix+"Strikes"]++
	b.out[prefix+"Hits"] += d.ExpectedHits()
	dps := total / b.f.seconds
	b.out[prefix+"DPS"] += dps
	b.out["FullDPS"] += dps
	b.out["TriggeredDPS"] += dps
}
