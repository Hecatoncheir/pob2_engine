package engine

import (
	"fmt"
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

var grantedActions = map[string]string{
	"WarBannerPlayer":              "war",
	"DefianceBannerPlayer":         "defiance",
	"DreadBannerPlayer":            "dread",
	"ConvalescenceActivePlayer":    "recharge",
	"GrimFeastResummonPlayer":      "revive",
	"StoneWardActivePlayer":        "stone",
	"LingeringIllusionSpawnPlayer": "copy",
}

func (q sequence) granted() string {
	if len(q.Linked) == 0 {
		return ""
	}
	if q.Root.Kind == "summon" && strings.HasPrefix(q.Linked[0].ID, "Command") {
		return "command"
	}
	return grantedActions[q.Linked[0].ID]
}

func (q sequence) prepareGranted(r *calculation.Result, source string) {
	kind := q.granted()
	if kind == "command" {
		q.describeCreature(r, source)
	}
	if kind == "war" || kind == "defiance" || kind == "dread" {
		assumption(r, source+".aura", "Во время действия знамени персонаж находится в ауре. Изменения защиты и меткости показаны для активной ауры отдельно от постоянных характеристик.")
	}
	if kind == "copy" {
		assumption(r, source+".copy", "Копия оставляет сгусток, если враг уничтожает её до истечения времени жизни. Подбор учитывается только в пределах времени существования сгустка.")
	}
	a := q.Linked[0]
	t := a.Timing(q.level)
	s := r.Stats
	s["ChainGranted"] = 1
	if cost := t.Cost["Mana"]; cost > 0 {
		s["BaseManaCost"] = cost
		setSupportedCost(r, r.Modifiers.Resolve("ManaCost", nil).Apply(cost, modifier.Exact))
	}
	if cd := a.Cooldown[q.level]; cd[1] > 0 {
		s["BaseCooldown"] = float64(cd[1]) / 1000
	}
	if t.Cast > 0 {
		s["Speed"] = 1 / t.Cast
		s["SequenceReady"] = 1
	}
}

type grantState struct {
	banner                                                bool
	stored, limit, prevented, perHit, gloryTick, lastGain float64
	remnant, revived, health, delayPickup, remainingTime  float64
	pickups                                               []float64
	addCharge                                             remainder
	activeTime, starts                                    float64
}

func (a *actionSeries) prepareGrant(m build.Model, r *calculation.Result) {
	a.duration = a.owner.damage.Mods.Resolve("SkillDuration", nil).Apply(a.child("base_skill_effect_duration")/1000, modifier.Exact)
	a.gated = true
	switch a.kind {
	case "war", "defiance", "dread":
		a.prepareBanner(m)
	case "stone":
		a.duration = a.child("stone_ward_guard_duration_ms") / 1000
		a.limit = a.root("stone_ward_maximum_stored_mitigated_physical_damage")
		a.prevented = max(0, configured(m, "physicalHit", 0)-r.Stats["EstimatedPhysicalHitTaken"])
		a.addStone(configured(m, "preventedPhysicalDamage", 0))
	case "revive":
		a.health = max(0, configured(m, "deadMinionLife", 0))
		a.remnant = math.Floor(max(0, configured(m, "grimRemnants", 0)))
		a.stored = min(a.root("grim_remnant_max_health_stored"), a.remnant*a.health*a.root("grim_remnant_health_stored_in_globe_%")/100)
	case "copy":
		a.delayPickup = configured(m, "remnantPickupSeconds", 0)
		a.remainingTime = a.child("base_remnant_duration_ms") / 1000
	case "command":
		a.interval = max(0, configured(m, "minionCommandCooldown", 0))
	}
}

func (a *actionSeries) prepareBanner(m build.Model) {
	a.banner = true
	a.required = math.Ceil(a.owner.damage.Mods.Resolve("BannerCost", nil).Apply(a.child("active_skill_requires_X_glory"), modifier.Exact))
	a.glory = max(0, min(a.required, configured(m, "initialGlory", 0)))
	a.perHit = a.child("active_skill_generates_mp_%_glory_per_attack_hit") / 100
	if m.Config["enemyUnique"].Value == "true" {
		a.perHit *= 1 + a.child("glory_generated_from_unique_monsters_+%_final")/100
	}
	a.perHit = a.owner.damage.Mods.Resolve("GloryGeneration", nil).Apply(a.perHit, modifier.Exact)
	a.prepareGlory(m)
}

func (a *actionSeries) prepareGlory(m build.Model) {
	c := clientScenario{mods: a.owner.damage.Mods, m: m}
	tick := c.gloryTick()
	if a.banner {
		tick += 2 * c.base("BannerGloryPerSecond")
	}
	a.gloryTick = c.apply("GloryGeneration", tick)
}

func (a *actionSeries) addStone(damage float64) {
	a.stored = min(a.limit, a.stored+max(0, damage)*a.root("stone_ward_gains_%_of_mitigated_physical_damage_as_guard")/100)
}

func (a *actionSeries) grantReady(f *fight) float64 {
	switch a.kind {
	case "command":
		return a.commandReady(f)
	case "recharge":
		return f.nextShieldLoss()
	case "stone":
		if a.stored <= 0 && f.defence != nil {
			return min(f.seconds, f.defence.next)
		}
		if a.stored <= 0 {
			return f.seconds
		}
	case "revive":
		if a.health <= 0 || a.stored < a.health {
			return f.seconds
		}
	}
	return f.now
}

func (a *actionSeries) grant(f *fight) {
	a.starts++
	a.activeTime += max(0, min(f.seconds, a.expires)-f.now)
	switch a.kind {
	case "war", "dread", "defiance":
		a.glory = max(0, a.glory-a.required)
		a.used += a.required
		f.placeStandards(a.expires)
		a.owner.ready = a.expires
	case "revive":
		count := math.Floor(a.stored / a.health)
		a.revived += count
		a.stored -= count * a.health
	case "stone":
		a.guard += a.stored
		if d := f.defence; d != nil {
			d.series.chainGuard = a.stored
			d.series.guardEnd = a.expires
		}
		a.stored = 0
		a.owner.ready = a.expires
	case "recharge":
		if d := f.defence; d != nil {
			d.series.shieldStart = f.now
			d.series.uninterrupted = a.expires
			a.owner.ready = a.expires + a.owner.damage.Stats["Cooldown"]
		}
	case "command":
		a.owner.ready = f.seconds
		if a.interval > 0 {
			a.owner.ready = f.now + a.interval
		}
		a.issueOrder(f)
		f.passive.commandArchon(f.now)
	}
}

func (a *actionSeries) copyOnRoll(f *fight) {
	cost := a.owner.damage.Stats["ManaCost"]
	if f.mana.current+timeEpsilon < cost {
		f.missed++
		f.poolMisses++
		return
	}
	f.mana.spend(cost)
	a.owner.uses++
	if a.death <= 0 || a.death >= a.duration || a.delayPickup >= a.remainingTime {
		return
	}
	at := f.now + a.death + a.delayPickup
	a.pickups = append(a.pickups, at)
}

func (a *actionSeries) pickup(f *fight) {
	if len(a.pickups) == 0 || a.pickups[0] > f.now+timeEpsilon {
		return
	}
	a.pickups = a.pickups[1:]
	n := 1 + a.addCharge.take(a.child("chance_%_to_create_additional_remnant")/100)
	a.remnant += n
	f.charges.grant(f.now, a.owner, power, n)
}

func (a *actionSeries) reportGrant(s map[string]float64, key string) {
	switch a.kind {
	case "command":
		a.reportCreature(s, key)
		s["MinionCommands"] += a.owner.uses
		s["MinionCommandMana"] += a.owner.uses * a.owner.damage.Stats["ManaCost"]
	case "revive":
		s[key+"MinionsRevived"] = a.revived
		s[key+"GrimLifeLeft"] = a.stored
	case "stone":
		s[key+"GuardGranted"] = a.guard
		s[key+"StoneStored"] = a.stored
	case "copy":
		s[key+"RemnantsCollected"] = a.remnant
	case "recharge":
		s[key+"Recharges"] = a.starts
	}
	if a.banner {
		a.reportAura(s, key)
	}
}

func (a *actionSeries) reportAura(s map[string]float64, key string) {
	s[key+"BannerSeconds"] = a.activeTime
	s[key+"BannerGloryRequired"] = a.required
	if a.starts == 0 {
		return
	}
	switch a.kind {
	case "war":
		s[key+"BannerAttackDamagePct"] = a.child("base_skill_buff_attack_damage_+%_final_to_apply")
		s[key+"BannerSpeedPct"] = a.child("base_skill_buff_banner_attack_speed_+%_to_apply")
		s[key+"BannerAccuracyPct"] = a.child("base_skill_buff_banner_accuracy_+%_to_apply")
	case "defiance":
		scale := 1 + a.child("base_skill_buff_armour_evasion_+%_final_to_apply")/100
		for _, stat := range []string{"Armour", "Evasion"} {
			s[key+"Banner"+stat] = math.Floor(s[stat] * scale)
		}
		s[key+"BannerMovementPct"] = a.child("base_skill_buff_movement_speed_+%_to_apply")
	case "dread":
		s[key+"BannerMaxElementalResistPct"] = a.child("base_skill_buff_additional_maximum_all_elemental_resistances_%_to_apply")
		s[key+"BannerAilmentThresholdPct"] = a.child("base_skill_buff_ailment_threshold_+%_final_to_apply")
		s[key+"BannerFlaskCharges"] = a.activeTime * a.child("base_skill_buff_flask_charge_per_min_to_apply") / 60
	}
	a.reportRefraction(s, key)
}
func (a *actionSeries) reportRefraction(s map[string]float64, key string) {
	armour, evasion := s["Armour"], s["Evasion"]
	if a.kind == "defiance" {
		armour, evasion = s[key+"BannerArmour"], s[key+"BannerEvasion"]
	}
	if pct := a.owner.bonus("BannerElementalArmour"); pct > 0 {
		s[key+"BannerElementalArmour"] = math.Floor(armour * pct / 100)
		s[key+"BannerExtraDeflection"] = math.Floor(evasion * a.owner.bonus("BannerDeflection") / 100)
	}
	if pct := a.owner.bonus("BannerExposure"); pct > 0 {
		s[key+"BannerExposurePct"] = math.Floor(armour/1000) * pct
	}
}

func (f *fight) bannerSpeed(g *damageGroup) float64 {
	scale := 1.0
	for _, a := range f.chainState.active {
		if a.kind == "war" && f.now < a.expires && clientmeta.HasTag(g.id, "Attack") {
			inc := g.damage.Mods.Resolve("Speed", modifier.Scope{"attack": true}).Increased
			scale *= 1 + a.child("base_skill_buff_banner_attack_speed_+%_to_apply")/max(1, 100+inc)
		}
	}
	return scale
}

func (a *actionSeries) grantAllowed(m build.Model, r *calculation.Result) bool {
	path := fmt.Sprintf("gem.%d.sequence", a.owner.index)
	if a.kind == "recharge" && configured(m, "incomingInterval", 0) == 0 {
		missing(r, path, "Для проверки перезарядки задайте интервал входящих ударов.")
		return false
	}
	if a.kind == "recharge" && r.Stats["EnergyShield"] <= 0 {
		missing(r, path, "Для перезарядки нужен энергетический щит.")
		return false
	}
	return true
}

func (f *fight) storeDamage(d *sharedDefence) {
	if d.series.chainGuard > 0 && f.now < d.series.guardEnd {
		return
	}
	for _, a := range f.chainState.active {
		if a.kind == "stone" {
			a.addStone(a.prevented)
		}
	}
}

func (f *fight) nextShieldLoss() float64 {
	if f.defence == nil {
		return f.seconds
	}
	if f.defence.series.shield >= f.defence.stats["EnergyShield"] {
		return min(f.seconds, f.defence.next)
	}
	return f.now
}
