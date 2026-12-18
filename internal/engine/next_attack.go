package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"math"
	"slices"
)

const (
	echoAction       = "EchoingStrikesPlayer"
	mantraAction     = "MantraOfDestructionPlayer"
	triskelionAction = "TriskelionCascadePlayer"
)

type nextAttack struct {
	mantra, echo, triskelion       *damageGroup
	mantraEnd, echoEnd, cascadeEnd float64
	meter                          comboMeter
	copies, echoHits, areas, kills int
	flames                         []float64
}

func (v *nextAttack) setup(m build.Model, r *calculation.Result, g *damageGroup, groups []*damageGroup) {
	match := func(other *damageGroup) bool { return eligibleGift(g.rite.id, other) }
	if !slices.ContainsFunc(groups, match) {
		missing(r, g.id, "Для усиления требуется подходящее умение в ротации. Без него дополнительные попадания не рассчитываются.")
	}
	switch g.rite.id {
	case echoAction:
		v.echoHits = int(configured(m, "echoOverlaps", 0))
		assumption(r, g.id, "Двойники поражают другие позиции. Повторные попадания по основной цели задаются отдельно.")
	case mantraAction:
		v.mantra = g
		v.kills = int(configured(m, "mantraKills", 0))
		v.meter = newCombo(m, g, max(1, g.rite.value("active_skill_required_number_of_combo_stacks")+g.damage.Stats["MantraComboQuality"]))
	case triskelionAction:
		v.areas = int(configured(m, "triskelionOverlaps", 0))
		assumption(r, g.id, "Трискелион создаёт три ветви. Количество дополнительных областей, задевающих основную цель, задаётся с учётом уменьшения площади.")
	}
}
func eligibleGift(action string, g *damageGroup) bool {
	if g.automatic || g.minion || g.rite != nil {
		return false
	}
	switch action {
	case echoAction:
		return clientmeta.HasTag(g.id, "Strike")
	case mantraAction:
		return staffAttack(g.id)
	case triskelionAction:
		return clientmeta.HasTag(g.id, "Cascadable") && clientmeta.IsSpell(g.id)
	}
	return false
}

func (f *fight) waitingForGift(g *damageGroup) bool {
	if g.rite == nil {
		return false
	}
	v := &f.gems.gifts
	switch g.rite.id {
	case eclipseAction:
		return f.gems.night.eclipse || f.gems.night.pool.current <= 0
	case mantraAction:
		return v.mantraEnd > f.now || !v.meter.available(f.now)
	case echoAction:
		return v.echoEnd > f.now || f.charges.pools[frenzy].current < g.rite.value("active_skill_requires_X_frenzy_charges")
	case triskelionAction:
		return v.cascadeEnd > f.now
	}
	return false
}

func (f *fight) gainMantra(landed float64) {
	v := &f.gems.gifts
	if v.mantra == nil {
		return
	}
	v.meter.gain(f.now, landed)
}

func (f *fight) prepareEmpower(g *damageGroup) {
	v := &f.gems.gifts
	a := g.rite
	until := f.now + a.value("base_osm_duration")/1000
	switch a.id {
	case mantraAction:
		f.gems.add("MantraComboSpent", v.meter.spend(f.now))
		v.mantraEnd = until
	case echoAction:
		v.echo = g
		n := f.charges.consume(g, frenzy, math.Inf(1))
		v.copies = int(a.value("skill_echoing_strikes_spawn_x_duplicants") + n*a.value("skill_echoing_strikes_spawn_x_duplicants_per_frenzy_charge_consumed"))
		v.echoEnd = until
	case triskelionAction:
		v.triskelion = g
		v.cascadeEnd = until
		g.ready = until
	}
}

func (f *fight) applyGift(g *damageGroup, cast float64) {
	v := &f.gems.gifts
	if f.now < v.mantraEnd && eligibleGift(mantraAction, g) {
		g.magic.mantra = v.mantra.rite.value("mantra_of_destruction_grant_all_damage_%_to_gain_as_chaos_with_attacks")
		f.gems.add("MantraEmpowered", 1)
		v.mantraEnd = 0
	}
	if f.now < v.echoEnd && eligibleGift(echoAction, g) {
		g.magic.echoes = min(v.copies, v.echoHits)
		g.magic.echoFactor = 1 + v.echo.rite.value("skill_echoing_strikes_duplicant_damage_+%_final")/100
		f.gems.add("EchoImages", float64(v.copies))
		v.echoEnd = 0
	}
	if f.now < v.cascadeEnd && eligibleGift(triskelionAction, g) {
		f.applyTriskelion(g, cast)
	}
}

func (f *fight) applyTriskelion(g *damageGroup, cast float64) {
	v := &f.gems.gifts
	src := v.triskelion
	a := src.rite
	count := 3 * int(a.value("number_of_triskelion_cascades_for_next_skill"))
	g.magic.areas = min(v.areas, count)
	g.magic.penalty = a.value("triskelion_cascade_next_skill_damage_+%_final") + src.damage.Stats["TriskelionQuality"]
	cd := cast * a.value("triskelion_cascade_cooldown_%_of_cast_time") / 100
	src.ready = f.now + cd/max(.01, src.damage.Mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact))
	f.gems.add("TriskelionAreas", float64(count))
	f.gems.stats["TriskelionAreaPct"] = a.value("triskelion_cascade_next_skill_area_of_effect_+%_final")
	f.gems.stats["TriskelionCooldown"] = src.ready - f.now
	v.cascadeEnd = 0
}

func (f *fight) finishGift(g *damageGroup, factor float64) {
	for range g.magic.echoes {
		f.extraStrike(g, factor*g.magic.echoFactor)
		f.gems.add("EchoImageHits", 1)
	}
	for range g.magic.areas {
		f.extraStrike(g, factor)
		f.gems.add("TriskelionHits", 1)
	}
	g.magic.echoes, g.magic.areas = 0, 0
	if g.magic.mantra > 0 {
		f.purpleFlames(g)
	}
}
func (f *fight) purpleFlames(g *damageGroup) {
	v := &f.gems.gifts
	if v.kills == 0 || g.damage.Stats["HitChance"] <= 0 {
		return
	}
	until := f.now + v.mantra.rite.value("base_secondary_skill_effect_duration")/1000
	for range min(v.kills, 10) {
		if len(v.flames) == 10 {
			v.flames = v.flames[1:]
		}
		v.flames = append(v.flames, until)
	}
	f.gems.add("PurpleFlamesGained", float64(min(v.kills, 10)))
}
func (f *fight) flameGain(g *damageGroup) float64 {
	v := &f.gems.gifts
	for len(v.flames) > 0 && v.flames[0] <= f.now {
		v.flames = v.flames[1:]
	}
	if len(v.flames) == 0 || g.minion {
		return 0
	}
	return float64(len(v.flames)) * v.mantra.rite.value("mantra_of_destruction_purple_flame_all_damage_%_gained_as_chaos")
}
