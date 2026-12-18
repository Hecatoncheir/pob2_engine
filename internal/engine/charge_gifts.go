package engine

import (
	"cmp"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
	"strings"
)

type giftRule struct {
	charge       int
	key, element string
}

var chargeGiftRules = map[string]giftRule{
	"SupportEmpoweredSparksPlayer":    {power, "support_on_power_charge_gain_next_X_spells_trigger_charged_spark_on_use", "Lightning"},
	"SupportEmpoweredSparksPlayerTwo": {power, "support_on_power_charge_gain_next_X_spells_trigger_charged_spark_on_use", "Cold"},
	"SupportLunarBombardmentPlayer":   {frenzy, "support_on_frenzy_charge_gain_next_X_attacks_trigger_empowered_moonbeam_on_use", ""},
	"SupportSevirasWrathPlayer":       {endurance, "support_on_endurance_charge_gain_next_X_attacks_trigger_seviras_wrath_beam_on_use", ""},
}

type chargeGift struct {
	*childAttack
	kind, remaining, limit, n int
	interval                  float64
}

func (a supportAction) chargeSlot(g build.Gem, slot int) bool {
	chains := clientmeta.Actions(g.ID)
	if len(chains) != 1 || len(chains[0].Linked) != 1 || len(chains[0].Linked[0].Parts) != 1 {
		return false
	}
	if _, ok := chargeGiftRules[chains[0].Root.ID]; !ok {
		return false
	}
	flat("ChargeGiftSlot")(a, float64(slot))
	return true
}

func (p *rotationPlan) prepareChargeGift(m build.Model, r *calculation.Result, g *damageGroup, mod modifier.Modifier, storms bool) {
	if storms || g.minion || g.automatic {
		warn(r, mod.Source, "Для запуска от получения заряда нужна обычная ротация героя.")
		return
	}
	gems := m.Groups[g.index-1].Gems
	support := gems[int(mod.Value)]
	chain := clientmeta.Actions(support.ID)[0]
	rule := chargeGiftRules[chain.Root.ID]
	a := chain.Linked[0]
	level := cmp.Or(int(g.damage.Stats["EffectiveGemLevel"]), gems[0].Level)
	v := &chargeGift{kind: rule.charge, limit: int(chain.Root.Parts[0].Value(support.Level, rule.key))}
	v.childAttack = &childAttack{hit: &damageGroup{id: a.ID, index: g.index, automatic: true, grantedAttack: a.Has("Attack")}, chance: 1, event: onChargeGift}
	count := int(configured(m, "grantedProjectilesOnTarget", 1))
	if rule.charge == power {
		v.sparks(g, a.Parts[0], rule.element, level, count)
	} else {
		v.beams(g, a, level, count, p.fight.gains.unique)
	}
	if v.hit.damage.Stats["AverageDamage"] <= 0 || !v.prepareCooldown(a, level) {
		missing(r, mod.Source, "Для связанного попадания нужны известные базовые параметры. Проверьте уровень и физический урон оружия.")
		return
	}
	assumption(r, mod.Source, "Усиление обновляется при получении заряда самой группой. Число попаданий по одной цели ограничено параметром снарядов и временем между попаданиями. Уровень запуска равен уровню основного умения.")
	g.children = append(g.children, v.childAttack)
	g.chargeGifts = append(g.chargeGifts, v)
	f := p.fight
	f.gems.chargeGifts = append(f.gems.chargeGifts, v)
}
func (v *chargeGift) sparks(g *damageGroup, p clientmeta.Part, element string, level, count int) {
	suffix := strings.ToLower(element) + "_damage"
	base := (p.Value(level, "spell_minimum_base_"+suffix) + p.Value(level, "spell_maximum_base_"+suffix)) / 2
	v.hit.damage = triggeredDamage(g.damage, p, level, base, element, "spell")
	v.interval = p.Value(level, "spark_min_time_between_target_clearing_ms") / 1000
	seconds := g.damage.Mods.Resolve("SkillDuration", nil).Apply(p.Value(level, "base_skill_effect_duration")/1000, modifier.Exact)
	v.n = min(count, int(p.Value(level, "base_number_of_projectiles")), int(math.Ceil(seconds/max(v.interval, .001))))
}
func (v *chargeGift) beams(g *damageGroup, a clientmeta.Action, level, count int, unique bool) {
	p := a.Parts[0]
	v.hit.damage = childDamage(g.damage, a, level, unique)
	v.hit.bloodOnHit = p.Value(level, "inflict_%_of_damage_as_corrupted_blood_on_hit")
	v.delay = p.Value(level, "wolf_lunar_blessing_beam_attack_delay_ms") / 1000
	v.interval = p.Value(level, "wolf_lunar_blessing_beam_attack_delay_between_beams_ms") / 1000
	v.n = min(count, 1+int(p.Value(level, "wolf_lunar_blessing_beam_attack_extra_beams_to_trigger")))
}
func (c *chargeSet) award(g *damageGroup, kind int, now, count float64) {
	p := &c.pools[kind]
	before := p.gained
	p.add(now, count)
	if p.gained <= before {
		return
	}
	for _, v := range g.chargeGifts {
		if v.kind == kind {
			v.remaining = v.limit
		}
	}
}

func (f *fight) useChargeGifts(g *damageGroup) {
	if g.automatic || g.minion {
		return
	}
	for _, v := range f.gems.chargeGifts {
		if v.remaining <= 0 {
			continue
		}
		tag := "Attack"
		if v.kind == power {
			tag = "Spell"
		}
		if clientmeta.HasTag(g.id, tag) {
			v.release(f)
		}
	}
}
func (v *chargeGift) release(f *fight) {
	s := v.hit.damage.Stats
	if s["StoredUses"] > 0 {
		v.stock.refill(f.now, s)
		if v.stock.stock == 0 {
			return
		}
		v.stock.take(f.now, s)
	}
	v.remaining--
	v.casts++
	for i := range v.n {
		at := f.now + v.delay + float64(i)*v.interval
		if at <= f.seconds+timeEpsilon {
			f.queueAttack(scheduledAttack{hit: v.hit, at: at, factor: 1})
		}
	}
}

func (f *fight) applyBloodBeam(g *damageGroup) {
	t := &f.gems
	n := g.damage.DamageOnHit() * g.damage.ExpectedHits() * g.bloodOnHit / 100
	if t.bloodCap > 0 {
		n = min(n, max(0, t.bloodCap-t.blood))
	}
	t.blood += n
	t.add("BeamBloodApplied", n)
}
