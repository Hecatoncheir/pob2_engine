package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

// Одна цель в области масла. При повторном разливе время перекрытия
// учитывается один раз, как и для остальных источников поджога.
type oilPatch struct {
	owner                                                 *damageGroup
	until, last, burning, slowSeconds, burnSeconds, total float64
	spark                                                 remainder
}

func oilStats(m build.Model, r *calculation.Result, g build.Gem, a clientmeta.Action, source string) bool {
	if len(a.Parts) != 2 {
		return false
	}
	main, oil := a.Parts[0].Stats, a.Parts[1]
	ratio := oil.Stats["skill_main_hand_total_attack_fire_damage_permyriad_to_add_as_unscalable_damage_to_oil_ground_ignite"]
	if ratio <= 0 || oil.Damage[g.Level] <= 0 || oil.Stats["active_skill_base_physical_damage_%_to_convert_to_fire"] != 100 || main["skill_base_oil_exposure_-_to_total_elemental_resistance"] != 30 {
		return false
	}
	s := r.Stats
	s["OilDurationMS"] = r.Modifiers.Resolve("SkillDuration", nil).Apply(main["base_secondary_skill_effect_duration"], modifier.Exact)
	s["OilSlowPct"] = -main["skill_base_oil_movement_speed_+%_final_to_apply"]
	s["OilIgniteFactor"] = ratio / 10000 * float64(oil.Damage[g.Level]) / 10000
	if m.Config["oilIgnitedGround"].Value == "true" {
		s["OilIgnitedGround"] = 1
	}
	s["GrenadeFuseSeconds"] = min(s["GrenadeFuseSeconds"], configured(m, "oilImpactSeconds", s["GrenadeFuseSeconds"]))
	assumption(r, source+".oil", "Цель остаётся в масле. Без времени контакта принят взрыв по запалу. Горение от масла оценено по урону огнём основной руки после конвертации. Из поджогов учитывается самый сильный средний урон.")
	return s["OilDurationMS"] > 0
}

func (f *fight) exposeAll(ms float64) {
	f.coldExposure.add(f.now, ms, 1, "Cold")
	f.lightningExposure.add(f.now, ms, 1, "Lightning")
	f.hazards.exposures = append(f.hazards.exposures, burnWindow{f.now + ms/1000, 1})
}

func (o *oilPatch) covered(now float64) bool {
	return o.burning == 0 && now < o.until
}

func (o *oilPatch) advance(now float64) {
	elapsed := max(0, min(now, o.until)-o.last)
	if o.burning > 0 {
		damage := elapsed * o.burning
		o.owner.oilDamage += damage
		o.total += damage
		o.burnSeconds += elapsed
	} else {
		o.slowSeconds += elapsed
	}
	o.last = now
}

func (f *fight) spillOil(g *damageGroup) {
	o := &f.oil
	o.advance(f.now)
	s := g.damage.Stats
	o.owner = g
	o.until = f.now + s["OilDurationMS"]/1000
	o.burning = 0
	f.exposeAll(s["OilDurationMS"])
	if s["OilIgnitedGround"] > 0 || o.spark.take(f.hazards.ignition(f.now)) > 0 {
		f.igniteOil()
	}
}

func (f *fight) igniteOil() {
	o := &f.oil
	if !o.covered(f.now) {
		return
	}
	o.advance(f.now)
	o.until = max(o.until, f.now+clientmeta.Ailments().IgniteSeconds)
	f.exposeAll((o.until - f.now) * 1000)
	o.burning = oilPerSecond(o.owner)
	f.hazards.burns = append(f.hazards.burns, burnWindow{o.until, 1})
}

func oilPerSecond(g *damageGroup) float64 {
	d := g.damage
	scope := native.HitScope("projectileAttack", "fire")
	scope["area"] = true
	var base float64
	for _, element := range []string{"physical", "fire"} {
		kind := modifier.Scope{element: true}
		base += (d.Mods.Resolve("DamageMin", kind).Base + d.Mods.Resolve("DamageMax", kind).Base) / 2
	}
	// У разлива своя доля атаки. Множитель прямого взрыва заменяем,
	// затем применяем сопротивление без пробития и повторного усиления.
	converted := d.Mods.Resolve("Damage", scope).Apply(base, modifier.Exact) * 100 / d.Stats["AttackDamagePct"]
	exposure := d.Mods.Resolve("ExposureEffect", nil).Apply(30, modifier.Exact)
	resist := d.Target.Resist["Fire"] - max(0, exposure-d.Target.ExposurePct)
	return converted * d.Stats["OilIgniteFactor"] * max(0, 1-resist/100)
}

func (o *oilPatch) report(s map[string]float64, end float64) {
	if o.owner == nil || end <= 0 {
		return
	}
	o.advance(end)
	s["OilSlowSeconds"] = o.slowSeconds
	s["OilBurnSeconds"] = o.burnSeconds
	s["OilIgniteDPS"] = o.total / end
}
