package engine

import (
	"fmt"
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

const shadowAssault = "ShadowAssaultPlayer"

type bladeSeries struct {
	dies                                                               bool
	parts                                                              native.HitParts
	hands                                                              []native.SkillDamage
	ambush                                                             []native.SkillDamage
	step, final, limit                                                 int
	fromStealth, repeat, free                                          bool
	lifetime, linked, nonFinal, period                                 float64
	nextIncoming, interval, ready, triggerCooldown                     float64
	stock, capacity                                                    int
	triggered                                                          int
	expiry                                                             []float64
	peak, finals, repeats, dashes, dashDamage, total, bonus, secondary float64
}

func (g *damageGroup) prepareBlades(m build.Model, r *calculation.Result, a *attackSeries) {
	b := &bladeSeries{nonFinal: 1, period: 1 / g.damage.Stats["Speed"], fromStealth: m.Config["inStealth"].Value == "true"}
	b.hands = bladeHands(g.damage, false)
	if b.fromStealth {
		b.ambush = bladeHands(g.damage, true)
	}
	if len(b.hands) == 2 {
		b.period = (b.period + 1/b.hands[1].Stats["Speed"]) / 2
	}
	g.blades = b
	chain := clientmeta.Actions(g.id)[0]
	if len(chain.Linked) == 1 && len(chain.Linked[0].Parts) > 0 {
		b.linked = chain.Linked[0].Parts[0].Damage[a.level] / a.part.Damage[a.level]
	}
	if a.id == shadowAssault {
		b.initShades(m, g.damage, a)
		b.scapegoat(m, g.damage)
		assumption(r, "rotation.shades", "Рывки выполняют живые тени в пределах лимита. Все тени находятся рядом с одной целью. Срок до гибели можно указать в условиях.")
	} else {
		assumption(r, "rotation.blades", "Оценка одной цели. Для вызванного действия учтена первая цель, состояния усреднены по ударам. Последующие усиления других умений не моделируются.")
	}
}

func bladeHands(d native.SkillDamage, ambush bool) []native.SkillDamage {
	hands := []native.SkillDamage{d}
	if ambush {
		hands[0] = bladeHand(d, false, true)
	}
	if d.Stats["OffHandSpeed"] > 0 {
		hands = append(hands, bladeHand(d, true, ambush))
	}
	return hands
}

// Повторяем расчёт попадания с параметрами другой руки. Общие прибавки
// экипировки и дерева уже находятся в списке, повторно их не добавляем.
func bladeHand(d native.SkillDamage, off, ambush bool) native.SkillDamage {
	s := d.Stats
	mods := slices.Clone(d.Mods)
	added := s["AddedAttackDamage"]
	if off {
		const key = "blade.offHand"
		added = applyHandElements(&mods, s)
		mods.Add("CritChance", modifier.Base, s["OffHandCrit"]-s["MainHandCrit"], key)
		mods.Add("Seconds", modifier.Base, 1/s["OffHandSpeed"]-1/s["WeaponSpeed"], key)
		for _, side := range []string{"Min", "Max"} {
			delta := s["OffHandPhysical"+side] - s["WeaponPhysical"+side]
			mods.Add("Damage"+side+".physical", modifier.Base, delta, key)
		}
	}
	if ambush {
		if mods.Resolve("AmbushPoison", nil).Base > 0 && mods.Resolve("PoisonChance", nil).Base < 100 {
			mods.Add("PoisonChance", modifier.Base, 100, "blade.ambush")
		}
		mods.Add("CritChance", modifier.Increase, mods.Resolve("AmbushCrit", nil).Increased, "blade.ambush")
		mods.Add("Damage", modifier.Increase, mods.Resolve("Damage", modifier.Scope{"ambush": true}).Increased-mods.Resolve("Damage", nil).Increased, "blade.ambush")
	}
	r := calculation.Result{Modifiers: mods, Stats: map[string]float64{
		"AddedAttackDamage": added, "HitChance": s["HitChance"],
		"AttackDamagePct": s["AttackDamagePct"], "QualityGainChaos": s["QualityGainChaos"],
	}}
	result, err := combinedHit(&r, "melee", "physical")
	if err != nil {
		return d
	}
	r.Stats["AverageDamage"], r.Stats["Speed"] = result.Average, result.Rate
	r.Stats["CritChance"], r.Stats["CritBonus"] = result.CritChance, result.CritBonus
	if off {
		r.Stats["WeaponPhysicalMin"], r.Stats["WeaponPhysicalMax"] = s["OffHandPhysicalMin"], s["OffHandPhysicalMax"]
		r.Stats["WeaponSpeed"] = s["OffHandSpeed"]
	}
	d.Stats, d.Mods = r.Stats, mods
	return d
}

func (b *bladeSeries) initShades(m build.Model, d native.SkillDamage, a *attackSeries) {
	s, mods := d.Stats, d.Mods
	// Третий удар использует второй набор характеристик, индексы с нуля.
	b.final = 2
	if b.fromStealth && a.part.Has("active_skill_skips_to_final_strike_when_ambushing") {
		b.step = b.final
	}
	b.repeat = s["RepeatFinalStrike"] > 0
	speed := mods.Resolve("Speed", native.HitScope("melee", "physical"))
	b.nonFinal = 1 + s["NonFinalSpeedPct"]/max(1, 100+speed.Increased)
	// Базовые правила Shade из KeywordPopups клиента 27353744.
	b.limit = int(max(0, 3+mods.Resolve("ShadeLimit", nil).Base))
	duration := mods.Resolve("SkillDuration", nil)
	duration.Increased += mods.Resolve("ShadeDuration", nil).Increased
	b.lifetime = duration.Apply(6, modifier.Exact)
	if mods.Resolve("InfiniteShades", nil).Base > 0 {
		b.lifetime = math.Inf(1)
		s["InfiniteShadeDuration"] = 1
	}
	protected := mods.Resolve("ProtectShadesWithoutHelmet", nil).Base > 0 && m.Slots["Helmet"] == 0
	if protected {
		s["ShadesProtected"] = 1
	} else {
		death := configured(m, "shadeLifetime", math.Inf(1))
		b.dies = death > 0 && death < b.lifetime
		b.lifetime = min(b.lifetime, death)
	}
	if !math.IsInf(b.lifetime, 1) {
		s["ShadeDuration"] = b.lifetime
	}
	s["ShadeLimit"] = float64(b.limit)
	s["ShadeElementalResistance"] = mods.Resolve("ShadeElementalResistance", nil).Base
	s["ShadeLife"] = mods.Resolve("ShadeLife", nil).Apply(a.part.Values[a.level]["skill_shade_base_maximum_life"], modifier.Floor)
	s["ShadeInterceptPct"] = mods.Resolve("ShadeIntercept", nil).Base
	s["ShadeRecoupPct"] = mods.Resolve("ShadeRecoup", nil).Base
	s["InitialDarkness"] = min(s["MaxDarkness"], configured(m, "initialDarkness", 0))
	for range min(b.limit, int(configured(m, "initialShades", 0))) {
		b.spawn(0)
	}
}

func (b *bladeSeries) spawn(now float64) {
	if b.limit <= 0 {
		return
	}
	for len(b.expiry) > 0 && (b.expiry[0] <= now+1e-9 || len(b.expiry) >= b.limit) {
		b.expiry = b.expiry[1:]
	}
	b.expiry = append(b.expiry, now+b.lifetime)
	b.peak = max(b.peak, float64(len(b.expiry)))
}

func (b *bladeSeries) stepTime(g *damageGroup) float64 {
	if b.step < b.final {
		return b.period / b.nonFinal
	}
	if b.fromStealth && g.series.id == "BladeOfNightPlayer" {
		return b.period / (1 + g.series.other.Stats["active_skill_attack_speed_+%_final"]/100)
	}
	return b.period
}

func (f *fight) bladeStep(g *damageGroup) {
	b := g.blades
	if !f.payBladeStep(g) {
		return
	}
	b.incoming(f.now)
	if b.free {
		b.repeats++
	} else {
		g.uses++
	}
	hands := b.hands
	factor := 1.0
	if !b.free {
		factor *= f.parry.consume(g.damage.Stats)
	}
	if b.fromStealth {
		hands = b.ambush
		factor *= 1 + g.magic.dark
	}
	if g.series.id == shadowAssault {
		b.shadowStep(f, g, hands, factor)
	} else {
		b.strike(f, g, hands, factor)
	}
	b.fromStealth = false
}

func (f *fight) payBladeStep(g *damageGroup) bool {
	b := g.blades
	if !b.free && !f.waitMana(g) {
		return false
	}
	end := f.now + g.attackTime()
	if end > f.seconds+1e-9 {
		f.until(f.seconds)
		return false
	}
	paid := b.free || f.pay(g)
	f.until(min(end, f.seconds))
	if f.dead || !paid {
		return false
	}
	return true
}

// Прибавка действует лишь для рывков теней и складывается с другими увеличениями урона.
func shadeHands(hands []native.SkillDamage) []native.SkillDamage {
	if len(hands) == 0 || !hands[0].Mods.Resolve("ShadeDamage", nil).Known && !hands[0].Mods.Resolve("SpectralShades", nil).Known {
		return hands
	}
	out := slices.Clone(hands)
	for i, hand := range out {
		hand.Mods = slices.Clone(hand.Mods)
		addPer(&hand.Mods, "ShadeDamage", "Damage", 1)
		if hand.Mods.Resolve("SpectralShades", nil).Known {
			hand.Mods.Add("SpectralConversion", modifier.Base, 1, "tree.shades")
		}
		out[i] = bladeHand(hand, false, false)
	}
	return out
}

func (b *bladeSeries) shadowStep(f *fight, g *damageGroup, hands []native.SkillDamage, factor float64) {
	// Значение 13 у GGG означает раздельные попадания обеими руками
	// на первом и третьем шаге. На втором работает одна рука.
	if b.step < b.final {
		if b.step == 1 {
			hands = hands[:1]
		}
		b.hit(f, g, hands, factor)
		b.step++
		return
	}
	b.finals++
	g.armour.final = true
	b.hit(f, g, hands, factor*g.series.ratio)
	g.armour.final = false
	b.spawn(f.now)
	b.watchShade(f, g)
	f.shadeCreated()
	hands = shadeHands(hands)
	for range b.expiry {
		b.dashes++
		b.dashDamage += b.hit(f, g, hands, factor*b.linked)
	}
	if b.repeat && !b.free {
		b.free = true
		return
	}
	b.step, b.free = 0, false
}

func (b *bladeSeries) strike(f *fight, g *damageGroup, hands []native.SkillDamage, factor float64) {
	a := g.series
	if a.id == "ShadowExtractionPlayer" {
		b.extract(f, g, hands, factor)
		return
	}
	if a.id == "EtherealKnivesPlayer" && b.fromStealth {
		return
	}
	active := hands
	trigger := g.damage.Stats["BladeDistance"] > a.part.Stats["melee_conditional_step_distance"]/10
	if a.id == "BladeOfNightPlayer" {
		trigger = true
		if !b.fromStealth {
			i := (int(g.uses) - 1) % len(hands)
			active = hands[i : i+1]
		} else if len(hands) > 1 {
			factor *= 1 + a.other.Stats["active_skill_damage_+%_final_while_dual_wielding"]/100
		}
	}
	b.hit(f, g, active, factor)
	if trigger && b.linked > 0 {
		b.secondary++
		b.hit(f, g, active[:1], factor*b.linked*g.damage.Stats["HitChance"]/100)
	}
}

func (b *bladeSeries) hit(f *fight, g *damageGroup, hands []native.SkillDamage, factor float64) float64 {
	original := g.damage
	before := b.total
	for _, hand := range hands {
		g.damage = hand
		f.remnantHit(hand.Stats)
		contribution := f.againstArmour(g).Scaled(factor).Calculate(1, nil)
		b.total += contribution.Hits
		b.parts.AddScaled(contribution.Parts, 1)
		b.bonus += contribution.BreakBonus
		f.strikeOnce(g, factor)
	}
	g.damage = original
	return b.total - before
}

func (b *bladeSeries) report(s map[string]float64, g *damageGroup, seconds float64) {
	key := fmt.Sprintf("Group%d", g.index)
	s[key+"HandHits"] = g.strikes
	g.series.secondaryHits = b.secondary + b.dashes
	if g.series.id != shadowAssault {
		return
	}
	s["FinalStrikes"] += b.finals
	s["FinalStrikeRepeats"] += b.repeats
	s["PeakShades"] = max(s["PeakShades"], b.peak)
	for _, expires := range b.expiry {
		if expires > seconds+1e-9 {
			s["ActiveShadesAtEnd"]++
		}
	}
	s["ShadeDashes"] += b.dashes
	b.incoming(seconds)
	s["ScapegoatTriggers"] += float64(b.triggered)
	s["ShadeDashDPS"] += b.dashDamage / seconds
	s["BladeHitDPS"] += (b.total - b.dashDamage) / seconds
}
