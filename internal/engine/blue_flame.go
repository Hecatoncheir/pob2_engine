package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	frostflameID   = "Metadata/Items/Gems/SkillGemBlueflameBracersFrostflame"
	chargedflameID = "Metadata/Items/Gems/SkillGemBlueflameBracersChargedflame"
)

type blueFlame struct {
	hit                             *damageGroup
	interval, perThreshold, buildup float64
	effect                          string
}

func describeBlueFlame(r *calculation.Result, gem build.Gem, source string) {
	q, ok := sequenceOf(gem)
	if !ok || len(q.Linked) != 1 || len(q.Linked[0].Parts) != 1 || q.Linked[0].Parts[0].Has("base_deal_no_damage") {
		warn(r, source, "Нет данных о связанном попадании при поджоге.")
		return
	}
	q.describe(r)
	r.Stats["SequenceReady"] = 1
	if gem.ID == frostflameID {
		assumption(r, source+".frostflame", "При новом поджоге от прямого попадания учтён один удар холодом. В данных клиента нет интервала повторения. До конца поджога цель нельзя поджечь снова.")
	} else {
		assumption(r, source+".chargedflame", "Удар молнией происходит при поджоге от прямого попадания и повторяется с интервалом из данных клиента. Повторный поджог возможен после окончания текущего.")
	}
}

func (p *rotationPlan) planBlueFlame(m build.Model, r *calculation.Result, g *damageGroup) {
	if !spiritAvailable(r, g.index) {
		return
	}
	q := g.socketSequence(m.Groups[g.index-1].Gems[0])
	kind, effect, key := "frostflame", "Freeze", "freeze"
	if g.id == chargedflameID {
		kind, effect, key = "chargedflame", "Electrocute", "electrocute"
	}
	a := &actionSeries{kind: kind, sequence: q, owner: g, passiveOnly: true}
	a.reactionParts()
	hit := a.hits[0]
	duration := q.child("active_skill_" + key + "_duration_+%_final")
	hit.damage.Mods.Add(effect+"Duration", modifier.More, duration, g.id)
	b := blueFlame{hit: hit, effect: effect, interval: q.child("active_skill_damage_tick_interval_ms") / 1000,
		perThreshold: q.child("active_skill_hit_damage_"+key+"_multiplier_+permyriad_final_per_1%_of_target_ailment_threshold_being_dealt_by_ignite_per_second") / 10000,
		buildup:      hit.damage.Mods.Resolve(effect+"Buildup", nil).Apply(1, modifier.Exact)}
	hit.damage.Stats[effect+"Multiplier"] = b.buildup
	r.Stats["BlueFlame"+effect+"DurationMorePct"] = duration
	if g.damage.Target.Threshold <= 0 {
		missing(r, "enemyAilmentThreshold", "Для усиления накопления состояния от поджога нужен порог состояний цели.")
	}
	t := &p.fight.gems
	t.flames = append(t.flames, b)
	t.track = true
	t.burns.enabled, t.burns.exclusive = true, true
	p.registerSequence(g, a, r)
}

// При снятии поджога остаток серии пропадает. Новое наложение запускает свою серию.
func (b blueFlame) strike(f *fight, serial int, dps float64) {
	t := &f.gems
	if serial != t.burns.serial || f.now+timeEpsilon >= t.igniteUntil {
		return
	}
	mult := b.buildup
	if threshold := b.hit.damage.Target.Threshold; threshold > 0 {
		mult *= 1 + b.perThreshold*100*dps/threshold
	}
	b.hit.damage.Stats[b.effect+"Multiplier"] = mult
	t.stats["BlueFlame"+b.effect+"Multiplier"] = mult
	f.extraStrike(b.hit, 1)
	if b.effect == "Electrocute" {
		f.electricHit(b.hit, b.hit.damage, mult, 1+f.hazards.rareUses+int(b.hit.bonus("ExtraElectrocuteUses")))
	}
	if b.interval > 0 && f.now+b.interval < f.seconds {
		f.queueAttack(scheduledAttack{at: f.now + b.interval, event: func(f *fight) { b.strike(f, serial, dps) }})
	}
}

func (f *fight) triggerBlueFlames(dps float64) {
	t := &f.gems
	t.burns.serial++
	t.add("BlueFlameIgnites", 1)
	for _, b := range t.flames {
		b.strike(f, t.burns.serial, dps)
	}
}
