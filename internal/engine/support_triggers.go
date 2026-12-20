package engine

import (
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

var windowOps = map[string]supportOp{
	"crossbow_reload_on_heavy_stun":                                             flat("ReloadOnStun"),
	"crossbow_load_x_bolts_on_dodge":                                            metric("BoltsOnRoll"),
	"active_skill_cannot_manually_reload":                                       rollReload,
	"chance_to_load_a_bolt_on_killing_an_enemy_%":                               metric("BoltOnKillChance"),
	"support_innervate_buff_base_duration_ms":                                   flat("InnervateMS"),
	"support_innervate_buff_grant_%_added_lightning_attack_damage":              flat("InnervateDamage"),
	"support_innervate_chance_to_shock_+%_final":                                more("ShockChance"),
	"support_stunning_magic_buff_duration_ms":                                   flat("PracticalMS"),
	"support_stunning_magic_grant_spell_damage_+%_final_buff_on_heavy_stunning": flat("PracticalDamage"),
	"support_blazing_crits_base_duration_ms":                                    flat("BlazingMS"),
	"support_blazing_crits_gain_%_fire_damage_with_attacks_on_critical_hit":     flat("BlazingDamage"),
	"support_fury_base_buff_duration":                                           flat("FuryMS"),
	"support_fury_buff_grant_%_added_physical_damage":                           flat("FuryDamage"),
	"support_fury_hit_damage_stun_multiplier_+%_final":                          more("StunBuildup"),
	"fully_break_enemies_armour_on_heavy_stun":                                  flat("StunBreak"),
	"shocks_reflected_to_self":                                                  flat("ReflectShock"),
	"support_thrill_of_the_kill_buff_base_duration_ms":                          flat("ThrillMS"),
	"support_thrill_of_the_kill_buff_grant_%_added_lightning_damage":            flat("ThrillDamage"),
	"support_thrill_of_the_kill_buff_shock_chance_+%":                           flat("ThrillChance"),
}

type buffWindow struct{ end, value, uptime float64 }

func (w *buffWindow) start(now, stop, ms, v float64) {
	if ms <= 0 || v <= 0 || now >= stop {
		return
	}
	end := min(stop, now+ms/1000)
	if now < w.end && (v < w.value || v == w.value && end <= w.end) {
		return
	}
	w.uptime += max(0, end-max(w.end, now))
	w.end, w.value = end, v
}
func (w buffWindow) at(now float64) float64 {
	if now < w.end {
		return w.value
	}
	return 0
}

type combatGains struct {
	lightImmune                                                 bool
	ash                                                         buffWindow
	rod                                                         buffWindow
	bloodFont, manaFont, angerFont                              buffWindow
	rend                                                        buffWindow
	cold, fire, lightning, physical, spell, thrill, shockChance buffWindow
	chilled, consecrated, shocked, selfDaze, selfShock          buffWindow
	hinder, chaosFreeze, sulphite, blind                        buffWindow
	stun, threshold, stuns, incisions                           float64
	projectileWeakness                                          float64
	startingWeakness                                            float64
	unique, opened, electrocuted                                bool
}

type hitProcs struct {
	aligned                        bool
	igniteExtra, shockExtra        float64
	enabled                        bool
	crit, shock, opening, incision remainder
	extra                          [5]float64
}

func (p *rotationPlan) prepareGains(m build.Model, r *calculation.Result) {
	w := &p.fight.gains
	w.lightImmune = m.Config["enemyLightStunImmune"].Value == "true" || m.Config["enemyHeavyStunned"].Value == "true"
	w.threshold = configured(m, "enemyHeavyStunThreshold", 0)
	if mult := r.Stats["EnemyStunThresholdMultiplier"]; mult > 0 {
		w.threshold *= mult
	}
	w.unique = m.Config["enemyUnique"].Value == "true" || opponentKind(m.Config["enemyProfile"].Value) == "unique"
	w.electrocuted = m.Config["enemyElectrocuted"].Value == "true"
	w.startingWeakness = configured(m, "criticalWeakness", 0)
	for _, g := range p.groups {
		p.fight.prepareForge(m, r, g)
		p.prepareHitProc(r, g)

	}
}
func (g *damageGroup) hasHitProc() bool {
	for _, key := range []string{"KnockbackWeakness", "OpeningWeakness", "IncisionOnHit", "BlazingMS", "SelfDazeMS", "InnervateMS", "ReflectShock", "ShockLanding", "ConsecratedLanding", "BiteMS", "ChilledGroundMS", "ThrillMS", "PracticalMS", "FuryMS", "StunBreak"} {
		if g.bonus(key) > 0 {
			return true
		}
	}
	return false
}

func (f *fight) hitWindows(g *damageGroup, prior float64, frozen bool) {
	f.moonbeams(g)
	f.bolts.observeShock(g.damage, f.now)
	f.logHitEffects(g.damage, prior, frozen)
	f.siphonHit(g, prior, frozen)
	if frozen {
		f.fangFrozen(g)
		f.actionGlory(g, "Freeze")
		f.immobiliseBreak(g, true)
	}
	f.retort(g, g.damage.ExpectedHits())
	if g.minion {
		return
	}
	f.loadOnKills(g)
	f.swordContact(g)
	f.stunOnHit(g)
	if g.support.procs.enabled {
		f.hitProcs(g, prior, frozen)
	}
	f.ringHollowBell(g)
}

func (f *fight) hitProcs(g *damageGroup, prior float64, frozen bool) {
	d := g.damage
	u := &g.support.procs
	hits := d.ExpectedHits()
	if hits <= 0 {
		return
	}
	w := &f.gains
	w.projectileWeakness = max(w.projectileWeakness, g.bonus("KnockbackWeakness"))
	if n := g.bonus("IncisionOnHit"); n > 0 {
		w.incisions += n * u.incision.take(hits)
	}
	if !w.opened && g.bonus("OpeningWeakness") > 0 && u.opening.take(hits) > 0 {
		w.opened = true
		f.passive.effects.weakness = min(10, max(w.startingWeakness, f.passive.effects.weakness)+g.bonus("OpeningWeakness"))
	}
	if g.bonus("ConsecratedLanding") > 0 {
		w.consecrated.start(f.now, f.seconds, groundMS(g, "ConsecratedMS"), 1)
	}
	if frozen {
		w.chilled.start(f.now, f.seconds, groundMS(g, "ChilledGroundMS"), 1)
		ms := g.bonus("BiteMS")
		if w.unique {
			ms = d.Mods.Resolve("BiteUnique", nil).Apply(ms, modifier.Exact)
		}
		w.cold.start(f.now, f.seconds, ms, g.bonus("BiteCold"))
	}
	if u.crit.take(hits*d.Stats["CritChance"]/100) > 0 {
		f.criticalWindows(g)
	}
	if g.bonus("InnervateMS")+g.bonus("ReflectShock") > 0 {
		f.shockWindows(g, u.shock.take(d.Events(prior).Shock) > 0)
	}
}

func groundMS(g *damageGroup, k string) float64 {
	return g.damage.Mods.Resolve("SupportGroundDuration", nil).Apply(g.bonus(k), modifier.Exact)
}
func (f *fight) criticalWindows(g *damageGroup) {
	w := &f.gains
	w.fire.start(f.now, f.seconds, g.bonus("BlazingMS"), g.bonus("BlazingDamage"))
	w.selfDaze.start(f.now, f.seconds, g.bonus("SelfDazeMS"), 1)
	if g.bonus("ShockLanding") > 0 && w.shocked.end <= f.now {
		w.shocked.start(f.now, f.seconds, groundMS(g, "ShockedGroundMS"), 1)
	}
}
func (f *fight) shockWindows(g *damageGroup, shocked bool) {
	w := &f.gains
	if shocked || f.hazards.electric.expires > f.now {
		w.lightning.start(f.now, f.seconds, g.bonus("InnervateMS"), g.bonus("InnervateDamage"))
	}
	if shocked && g.bonus("ReflectShock") > 0 {
		mod := g.damage.Mods
		ms := mod.Resolve("ShockDuration", nil).Apply(clientmeta.Ailments().ShockSeconds*1000, modifier.Exact)
		magnitude := mod.Resolve("ShockMagnitude", nil).Apply(clientmeta.Ailments().ShockPct, modifier.Exact)
		w.selfShock.start(f.now, f.seconds, ms, magnitude)
	}
}
func (f *fight) buildStun(g *damageGroup) {
	w := &f.gains
	if f.crushAligned(g) {
		f.heavyStun(g)
		return
	}
	bonus := f.mounted.bonus(f.now)
	if g.damage.Target.BrokenArmour {
		bonus += g.armour.consumeStun
	}
	w.stun += g.damage.HeavyStunWithBonus(g.damage.DirectHits(), g.isMelee(), clientmeta.HasTag(g.id, "Projectile"), bonus)
	if w.stun < w.threshold {
		return
	}
	f.heavyStun(g)
}

func (f *fight) heavyStun(g *damageGroup) {
	w := &f.gains
	w.stun = 0
	w.stuns++
	f.runicStun(g)
	if chance := g.bonus("StunCharge"); chance > 0 {
		n := g.effects.stun.take(f.charges.enemyPower * chance / 100)
		f.charges.grant(f.now, g, endurance, n)
	}
	f.intimidateAligned(g)
	if a := f.chainState.bloodMark; a != nil {
		a.consumeMark(f, true)
	}
	f.actionGlory(g, "Stun")
	if g.support.forge.gain > 0 {
		f.gems.forge.marked = true
		f.gems.forge.until = f.now + f.gems.forge.duration
	}
	if g.support.combat.impactRadius > 0 {
		g.support.combat.impact++
	}
	f.reloadOnStun(g)
	w.physical.start(f.now, f.seconds, g.bonus("FuryMS"), g.bonus("FuryDamage"))
	w.spell.start(f.now, f.seconds, g.bonus("PracticalMS"), g.bonus("PracticalDamage"))
	if a := f.armour; a != nil && !g.armour.implode && g.bonus("StunBreak") > 0 {
		f.applyBreak(g, a.base)
		a.record(f.now)
	}
}
func (f *fight) thrill(g *damageGroup) {
	w := &f.gains
	if !g.damage.Target.Shocked && !w.electrocuted && f.hazards.electric.expires <= f.now {
		return
	}
	w.thrill.start(f.now, f.seconds, g.bonus("ThrillMS"), g.bonus("ThrillDamage"))
	w.shockChance.start(f.now, f.seconds, g.bonus("ThrillMS"), g.bonus("ThrillChance"))
}

// Усиления общие для персонажа. Источник состояния и получатель
// прибавки могут находиться в разных группах умений.
func (f *fight) grantHit(g *damageGroup, d native.SkillDamage) native.SkillDamage {
	w := &f.gains
	d = g.chillyBlade(d)
	if g.minion {
		return d
	}
	if w.chaosFreeze.at(f.now) > 0 || w.shockChance.at(f.now) > 0 {
		d.Mods = slices.Clone(d.Mods)
		if w.chaosFreeze.at(f.now) > 0 {
			d.Mods.Add("ChaosFreeze", modifier.Base, 1, "support.chaoticFreeze")
		}
		if chance := w.shockChance.at(f.now); chance > 0 {
			d.Mods.Add("ShockChance", modifier.Increase, chance, "support.thrill")
		}
	}
	if g.link != nil {
		return f.elementalHit(g, d)
	}
	return f.elementalHit(g, f.timedGains(g, d))
}

func (f *fight) timedGains(g *damageGroup, d native.SkillDamage) native.SkillDamage {
	w := &f.gains
	spell := w.spell.at(f.now)
	gain := [5]float64{w.physical.at(f.now) + f.rewards.edgeAt(f.now) + f.gems.inspiration.at(f.now), w.cold.at(f.now) + f.gems.guardEffects.fang.at(f.now), w.fire.at(f.now) + w.angerFont.at(f.now) + g.temporaryFire + g.support.forge.fire, w.lightning.at(f.now) + w.rod.at(f.now) + w.thrill.at(f.now) + w.sulphite.at(f.now) + w.rend.at(f.now), 0}
	if p := &f.gems.powerEffects; f.now < p.until {
		gain[4] += p.chaos
	}
	if f.now < f.gems.mightUntil && !f.gems.hasMight {
		gain[4] += 30
	}
	if g.armour.disk {
		gain[3] += g.bonus("DiskLightning")
	}
	if slam := g.support.slam; slam != nil && slam.boosted {
		gain[0] += slam.gain
	}
	gain[4] += g.magic.mantra + f.flameGain(g)
	gain[3] += g.magic.lightning + f.gems.magic.voltaic.at(f.now)
	if d.Stats["AttackDamagePct"] <= 0 {
		gain[2] = 0
	}
	gain[2] += g.magic.fire
	f.applyStolen(&gain)
	if spell == 0 && gain == [5]float64{} {
		return d
	}
	if !clientmeta.HasTag(g.id, "Spell") {
		spell = 0
	}
	return g.addTimedDamage(d, gain, spell)
}
func (g *damageGroup) addTimedDamage(d native.SkillDamage, gain [5]float64, spell float64) native.SkillDamage {
	base := d.Stats["AverageDamage"]
	if base <= 0 {
		return d
	}
	d.Stats = maps.Clone(d.Stats)
	added := 0.
	for i, name := range damageElements {
		key := name + "Average"
		part := d.Stats[key] * spell / 100
		if gain[i] > 0 {
			part += g.gainAverage(d, strings.ToLower(name), gain[i]) * (1 + spell/100)
		}
		g.support.procs.extra[i] += part
		d.Stats[key] += part
		added += part
	}
	d.Stats["AverageDamage"] += added
	return d
}

func (g *damageGroup) gainAverage(d native.SkillDamage, element string, pct float64) float64 {
	raw := &calculation.Result{Modifiers: d.Mods}
	_, _, _, total := gainBases(raw)
	kind := "spell"
	if d.Stats["AttackDamagePct"] > 0 {
		kind = "melee"
	}
	if clientmeta.HasTag(g.id, "Projectile") {
		if kind == "spell" {
			kind = "projectileSpell"
		} else {
			kind = "projectileAttack"
		}
	}
	scope := native.HitScope(kind, element)
	scope["area"] = d.Mods.Resolve("AreaHit", nil).Known
	mod := d.Mods.Resolve("Damage", scope)
	fraction := d.Stats["AverageDamage"] / math.Max(1e-9, g.damage.Stats["AverageDamage"])
	return mod.Apply((total.Min+total.Max)*pct/200, modifier.Exact) * fraction * (1 + d.Stats["CritChance"]*d.Stats["CritBonus"]/10000)
}

func (u *hitProcs) mean(d native.SkillDamage, strikes float64) native.SkillDamage {
	if (u.extra == [5]float64{} && u.igniteExtra+u.shockExtra == 0) || strikes <= 0 {
		return d
	}
	d.Stats = maps.Clone(d.Stats)
	if u.igniteExtra+u.shockExtra > 0 {
		d.Stats["UnboundIgnite"] += u.igniteExtra / strikes
		d.Stats["UnboundShock"] += u.shockExtra / strikes
	}
	for i, name := range damageElements {
		d.Stats[name+"Average"] += u.extra[i] / strikes
		d.Stats["AverageDamage"] += u.extra[i] / strikes
	}
	return d
}

func (w *combatGains) report(s map[string]float64) {
	for name, window := range map[string]buffWindow{
		"FontOfBlood": w.bloodFont, "FontOfMana": w.manaFont, "FontOfAnger": w.angerFont,
		"Sulphite": w.sulphite, "FlashBlind": w.blind, "CoveredInAsh": w.ash,
		"IceBite": w.cold, "WyvernRend": w.rend, "Innervate": w.lightning, "BlazingCritical": w.fire,
		"OverpoweringFury": w.physical, "PracticalMagic": w.spell, "Thrill": w.thrill,
		"ChilledGround": w.chilled, "ConsecratedGround": w.consecrated, "ShockedGround": w.shocked,
		"SelfDaze": w.selfDaze, "ReflectedShock": w.selfShock, "Hinder": w.hinder, "ChaosFreeze": w.chaosFreeze,
	} {
		if window.uptime > 0 {
			s[name+"ActiveSeconds"] = window.uptime
			s[name+"Magnitude"] = window.value
		}
	}
	if w.projectileWeakness > 0 {
		s["ProjectileWeaknessPct"] = w.projectileWeakness
	}
	if w.incisions > 0 {
		s["IncisionsApplied"] = w.incisions
	}
	if w.stuns > 0 {
		s["EstimatedHeavyStuns"] = w.stuns
	}
}

// Цель остаётся на заряженной земле. Обычный шок и шок от поверхности
// не суммируются. При перекрытии учитываем сильнейший из них.
func groundShock(shock float64, s map[string]float64) float64 {
	if s["ShockedGroundActiveSeconds"] <= 0 || s["RotationSeconds"] <= 0 {
		return shock
	}
	fraction := min(1, s["ShockedGroundActiveSeconds"]/s["RotationSeconds"])
	return shock + max(0, clientmeta.Ailments().ShockPct-shock)*fraction
}

func (p *rotationPlan) prepareHitProc(r *calculation.Result, g *damageGroup) {
	w := &p.fight.gains
	g.support.procs.enabled = g.hasHitProc()
	if g.bonus("StunCharge")+g.bonus("PracticalMS")+g.bonus("FuryMS")+g.bonus("StunBreak")+g.bonus("ForgeGain")+g.bonus("ReloadOnStun") > 0 {
		if w.threshold <= 0 {
			missing(r, "enemyHeavyStunThreshold", "Для срабатывания при тяжёлом оглушении укажите порог оглушения цели.")
		}
		assumption(r, "support.stun", "Счётчик оглушения накапливается от попаданий всех групп, после достижения порога обнуляется. Восстановление цели между оглушениями не задано.")
	}
	if g.bonus("BiteMS") > 0 && p.fight.frost.threshold <= 0 && g.link == nil {
		missing(r, "freezeThreshold", "Для усиления при заморозке укажите порог заморозки цели.")
	}
	if g.support.procs.enabled {
		assumption(r, "support.hits", "Прибавки после попадания действуют со следующего удара. Доли вероятных событий суммируются до целого срабатывания. Задержка сети и случайный разброс не моделируются.")
	}
}
