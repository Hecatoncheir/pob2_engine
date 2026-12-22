package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

var standardGainKeys = map[string]string{
	"CulturalBannerMarakethWhirlwindPlayer": "cultural_banner_maraketh_buff_damage_%_to_gain_as_cold",
	"CulturalBannerKaruiStonePlayer":        "cultural_banner_karui_buff_damage_%_to_gain_as_fire",
	"CulturalBannerVaalBloodPoolPlayer":     "cultural_banner_vaal_ground_damage_%_to_gain_as_physical",
	"CulturalBannerKalguurRunePlayer":       "cultural_banner_kalguur_buff_damage_%_to_gain_as_lightning",
}

type standardState struct {
	cold, fire, physical       buffWindow
	plate                      platingState
	feast                      revelryState
	outside                    bool
	armour, evasion, lightning buffWindow
	encounter                  native.Encounter
	mods                       modifier.List
	level                      int
}

func (f *fight) setupStandards(c *Calculator, m build.Model, r *calculation.Result) {
	v := &f.gems.standards
	v.outside = m.Config["outsideStandardBuff"].Value == "true"
	v.level, v.mods = m.Level, r.Modifiers
	if r.Stats["PlatingLimit"] > 0 || r.Stats["ChargeRegulationDefenceMorePct"] > 0 {
		v.encounter, _ = c.encounter(m, &calculation.Result{})
		return
	}
	for _, a := range f.chainState.active {
		if a.kind == "rune" {
			r.Stats["RuneGuardAbsorbed"] = 0
		}
		if a.kind == "wind" || a.kind == "stoneBurst" {
			v.encounter, _ = c.encounter(m, &calculation.Result{})
			return
		}
	}
}

func (f *fight) whirlwind(a *actionSeries) {
	v := &f.gems.standards
	s := f.gems.stats
	ms := a.child("base_secondary_skill_effect_duration")
	f.gains.blind.start(f.now, f.seconds, 4000, 20)
	f.gains.hinder.start(f.now, f.seconds, a.root("base_secondary_cooldown_modifiable_repeat_interval_ms"), -a.child("active_skill_base_slow_debuff_movement_speed_+%_final"))
	if v.outside || s == nil {
		return
	}
	items := 0.
	for _, key := range []string{"BodyBaseEvasion", "OuterBaseEvasion", "ShieldItemEvasion"} {
		items += v.mods.Resolve(key, nil).Base
	}
	bonus := math.Floor(items/10) * a.child("cultural_banner_maraketh_buff_base_total_evasion_+_per_10_base_evasion_rating_on_equipped_armour_items")
	v.evasion.start(f.now, f.seconds, ms, bonus)
	v.cold.start(f.now, f.seconds, ms, a.standardGain())
	s["StandardEvasionBase"] = bonus
	s["StandardEvasionSeconds"] = v.evasion.uptime
}
func (f *fight) karuiStone(a *actionSeries) {
	v := &f.gems.standards
	if v.outside || f.gems.stats == nil {
		return
	}
	v.fire.start(f.now, f.seconds, a.child("base_secondary_skill_effect_duration"), a.standardGain())
	items := v.mods.Resolve("ItemArmour", nil).Base
	bonus := math.Floor(items/10) * a.child("cultural_banner_karui_buff_base_total_armour_+_per_10_base_armour_on_equipped_armour_items")
	v.armour.start(f.now, f.seconds, a.child("base_secondary_skill_effect_duration"), bonus)
	f.gems.stats["StandardArmourBase"] = bonus
	f.gems.stats["StandardArmourSeconds"] = v.armour.uptime
}

func (f *fight) bloodGround(a *actionSeries) {
	if f.gems.standards.outside {
		return
	}
	ms := a.child("base_secondary_skill_effect_duration")
	pct := a.child("cultural_banner_vaal_ground_damage_taken_goes_to_life_over_4_seconds_%")
	f.gems.standards.physical.start(f.now, f.seconds, ms, a.standardGain())
	f.gems.add("BloodGroundEntries", 1)
	if f.defence != nil {
		v := &f.defence.series
		v.vaalEnd = f.now + ms/1000
		v.vaalPct = pct
	}
}

func (a *actionSeries) runeEffect(d *native.SkillDamage, p clientmeta.Part) {
	s := d.Stats
	s["RuneGuard"] = p.Value(a.level, "cultural_banner_kalguur_buff_grant_X_guard")
	key := standardGainKeys["CulturalBannerKalguurRunePlayer"]
	s["RuneExtraLightning"] = p.Value(a.level, key) + a.Linked[0].QualityBonus(a.quality, key)
	s["RuneDurationMS"] = p.Value(a.level, "base_secondary_skill_effect_duration")
	if p.Has("base_lightning_damage_can_electrocute") && !d.Mods.Resolve("CannotElectrocute", nil).Known {
		s["ElectrocuteMultiplier"] = d.Mods.Resolve("ElectrocuteBuildup", nil).Apply(1, modifier.Exact)
	}
}
func (f *fight) runeContact(g *damageGroup) {
	s := g.damage.Stats
	if s["ConductiveRuneStrike"] > 0 {
		f.electricHit(g, g.damage, s["ElectrocuteMultiplier"], 1+f.hazards.rareUses)
		return
	}
	if s["RuneDurationMS"] <= 0 {
		return
	}
	f.electricHit(g, g.damage, s["ElectrocuteMultiplier"], 1+f.hazards.rareUses)
	v := &f.gems.standards
	if v.outside {
		return
	}
	v.lightning.start(f.now, f.seconds, s["RuneDurationMS"], s["RuneExtraLightning"])
	f.gems.stats["RuneLightningSeconds"] = v.lightning.uptime
	f.gems.stats["RuneGuard"] = s["RuneGuard"]
	if f.defence != nil {
		p := &f.defence.series
		p.runeGuard = s["RuneGuard"]
		p.runeEnd = f.now + s["RuneDurationMS"]/1000
	}
}
func (a *actionSeries) standardGain() float64 {
	return a.child(standardGainKeys[a.Linked[0].ID])
}

func (f *fight) standardDamage(g *damageGroup) {
	if g.minion || g.damage.Stats["RuneDurationMS"] > 0 {
		return
	}
	v := &f.gems.standards
	bonus := [5]float64{v.physical.at(f.now), v.cold.at(f.now), v.fire.at(f.now), v.lightning.at(f.now)}
	if bonus == [5]float64{} {
		return
	}
	g.damage = g.addTimedDamage(g.damage, bonus, 0)
	if bonus[3] > 0 {
		f.gems.add("RuneEmpoweredHits", g.damage.ExpectedHits())
	}
}
func (p *defenceSeries) standardGuard(hit float64, s map[string]float64) float64 {
	if p.at < p.runeEnd {
		n := min(hit, p.runeGuard)
		s["RuneGuardAbsorbed"] += n
		p.runeGuard -= n
		hit -= n
	}
	if hit > 0 && p.at < p.vaalEnd {
		debt := hit * min(100, p.vaalPct) / 100
		p.deferred = append(p.deferred, lifeDebt{p.at + 4, debt / 4})
		s["BloodGroundDeferred"] += debt
		hit -= debt
	}
	return hit
}
