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

const arenaBlood = "WeaponmasterBloodLossReservationPlayer"
const bloodHunt = "BloodHuntPlayer"
const bloodHuntGem = "Metadata/Items/Gems/SkillGemBloodHunt"
const bloodHuntSkewer = "attack.bloodHunt.skewer"
const arenaQualityStat = "skill_grants_%_of_physical_hit_damage_you_deal_causes_additional_blood_loss"

func arenaBloodBuff(r *calculation.Result, value func(string) float64, source string) {
	s := r.Stats
	s["ArenaBloodHitPct"] = value(arenaQualityStat)
	s["ArenaBloodConsumeLeechPct"] = value("skill_grants_leech_life_equal_to_%_blood_loss_consumed")
	s["ArenaBloodKillLeechPct"] = value("skill_grants_leech_%_blood_loss_of_target_on_kill")
	r.Modifiers.Add("BloodLossLeechPct", modifier.Base, s["ArenaBloodKillLeechPct"], source)
}

type bloodGroundWindow struct{ from, until, rate float64 }

type arenaBloodLoss struct {
	active, dead                         bool
	stock, initial, missing, cap, es     float64
	hitPct, consumePct, killPct          float64
	hits, dots, spent, consumeHP, killHP float64
	last, bleedDone                      float64
	dashPending, dashRate, dashLost      float64
	external, shock                      float64
	bleed                                native.BleedSeries
	fields                               []bloodGroundWindow
	leech                                native.LeechSource
}

func (b *arenaBloodLoss) prepare(m build.Model, r *calculation.Result, target native.Target) {
	s := r.Stats
	hunt := grantedGroup(m, bloodHuntGem) > 0 || hasDash(m)
	if !hunt && s["ArenaBloodHitPct"] <= 0 {
		return
	}
	b.active = true
	b.hitPct, b.consumePct = s["ArenaBloodHitPct"], s["ArenaBloodConsumeLeechPct"]
	b.killPct = r.Modifiers.Resolve("BloodLossLeechPct", nil).Base
	b.leech = native.SkillDamage{Mods: r.Modifiers}.LeechSource("Life", 0, false, false)
	b.cap, b.es = s["EnemyLife"], s["EnemyEnergyShield"]
	if b.cap <= 0 {
		b.cap = configured(m, "enemyMaxLife", 0)
	}
	if b.cap <= 0 {
		b.cap = math.Inf(1)
	}
	b.initial = min(b.cap, configured(m, "initialBloodLoss", 0))
	b.stock, b.missing = b.initial, b.initial
	if !math.IsInf(b.cap, 1) {
		b.missing = max(b.missing, b.cap*(1-configured(m, "enemyLifePct", 100)/100))
	}
	b.dead = b.missing >= b.cap
	b.shock = 1
	if target.Shocked {
		b.shock += clientmeta.Ailments().ShockPct / 100
	}
	b.external = configured(m, "externalBloodLossPhysicalDPS", 0)
	if hunt {
		b.bleed.TrackGroups()
	}
	assumption(r, "rotation.bloodLoss", "Запас потери крови ограничен недостающей жизнью одной цели. Учитываются начальный запас, физические попадания, кровотечение и заданный внешний физический периодический урон. Восстановление цели в этом запасе не моделируется.")
}

func (b *arenaBloodLoss) lose(damage float64, shield bool) {
	if shield {
		absorbed := min(damage, b.es)
		b.es -= absorbed
		damage -= absorbed
	}
	b.missing = min(b.cap, b.missing+damage)
	b.dead = b.missing >= b.cap
}

func (b *arenaBloodLoss) gain(amount float64) float64 {
	added := min(amount, max(0, b.missing-b.stock))
	b.stock += added
	return added
}

func (b *arenaBloodLoss) ground(from, until, rate float64) {
	if b.active && until > from && rate > 0 {
		b.fields = append(b.fields, bloodGroundWindow{from, until, rate})
	}
}

func (b *arenaBloodLoss) advance(now float64) {
	if !b.active || now <= b.last {
		return
	}
	b.advanceDashLoss(now)
	bleed := b.bleed.Damage(now)
	damage := b.shock * (bleed - b.bleedDone)
	for _, field := range b.fields {
		damage += max(0, min(now, field.until)-max(b.last, field.from)) * field.rate * b.shock
	}
	damage += (now - b.last) * b.external
	b.fields = slices.DeleteFunc(b.fields, func(w bloodGroundWindow) bool { return w.until <= now })
	b.last, b.bleedDone = now, bleed
	if !b.dead && damage > 0 {
		b.lose(damage, true)
		b.dots += b.gain(damage)
	}
}

func (f *fight) arenaHit(g *damageGroup, d native.SkillDamage, chance, more, weight float64) {
	b := &f.arena
	if !b.active && f.agony == nil {
		return
	}
	if d.ExpectedHits() <= 0 || d.Stats["AverageDamage"] <= 0 {
		return
	}
	if b.active && weight == 1 {
		b.bleed.AddFrom(d, f.now, chance, more, g.index)
	}
	parts, broken := d.DirectParts(), d.BreakParts()
	expectedHits := d.ExpectedHits()
	shock := 1.
	if d.Target.Shocked {
		shock += clientmeta.Ailments().ShockPct / 100
	}
	damage := weight * (parts.Total()*shock + broken.Total()*expectedHits)
	physical := weight * (parts.Physical()*shock + broken.Physical()*expectedHits)
	f.arenaHitDamage(damage, physical, g.minion)
}

func (f *fight) arenaHitDamage(damage, physical float64, minion bool) {
	f.agony.hit(f.now, damage)
	b := &f.arena
	if !b.active || b.dead || damage <= 0 {
		return
	}
	b.lose(damage, true)
	if minion {
		return
	}
	b.hits += b.gain(physical * b.hitPct / 100)
	if b.dead {
		b.killHP += f.arenaLeech(b.stock * b.killPct / 100)
	}
}

func (f *fight) arenaLeech(amount float64) float64 {
	before := f.life.generated
	source := f.arena.leech
	f.life.addLeech(f.now, amount*source.Amount*(1-f.resistance/100), source)
	return f.life.generated - before
}

func (f *fight) spendBloodLoss(want float64) float64 {
	b := &f.arena
	loss := min(want, b.stock)
	b.stock -= loss
	b.spent += loss
	b.bleed.Consume(f.now)
	b.consumeHP += f.arenaLeech(loss * b.consumePct / 100)
	return loss
}

func (f *fight) bloodHunt(g *damageGroup, a *attackSeries, factor float64) {
	before := f.arena.stock
	f.strikeOnce(g, factor)
	landed := a.sequence.landed.take(g.damage.ExpectedHits()) >= 1
	threshold := a.part.Stats["blood_hunt_X_blood_loss_consumed_to_explode"]
	if a.follow == nil || !landed || before < threshold || f.arena.dead {
		return
	}
	loss := f.spendBloodLoss(before)
	f.followupHit(g, a.follow.normal, factor)
	lifeLoss := loss * a.other.Stats["blood_hunt_explosion_%_blood_loss_to_deal_as_life_loss"] / 100
	f.arena.lose(lifeLoss, false)
	f.gems.add("BloodHuntLifeLoss", lifeLoss)
	step := a.other.Value(a.level, "blood_hunt_X_blood_loss_consumed_for_skill_area_of_effect_+%_final")
	if step > 0 {
		f.gems.add("BloodHuntAreaPct", min(500, math.Floor(loss/step)*a.other.Stats["blood_hunt_skill_area_of_effect_+%_final_per_X_blood_loss_consumed_up_to_500%"]))
	}
}

func (b *arenaBloodLoss) report(s map[string]float64, seconds float64) {
	if !b.active {
		return
	}
	s["BloodLossInitial"], s["BloodLossRemaining"] = b.initial, b.stock
	s["BloodLossFromHits"], s["BloodLossFromPhysicalDot"] = b.hits, b.dots
	s["BloodLossConsumed"] = b.spent
	if b.dashLost+b.dashPending > 0 {
		s["RendingDashLifeLoss"] = b.dashLost
		s["RendingDashLifeLossPending"] = b.dashPending
	}
	s["ArenaBloodConsumeLeech"], s["ArenaBloodKillLeech"] = b.consumeHP, b.killHP
	if b.spent <= 0 {
		return
	}
	s["BloodLossBleedTimeline"] = 1
	for group, amount := range b.bleed.GroupDamage() {
		s[fmt.Sprintf("Group%dBloodLossBleedDPS", group)] = amount / seconds
	}
}

func groupBleed(s map[string]float64, g *damageGroup, pooled float64) float64 {
	if s["BloodLossBleedTimeline"] == 0 {
		return pooled
	}
	prefix := fmt.Sprintf("Group%d", g.index)
	bleed, known := s[prefix+"BloodLossBleedDPS"]
	if !known {
		return 0
	}
	delete(s, prefix+"BloodLossBleedDPS")
	s[prefix+"BleedDPS"] = bleed
	return bleed
}
