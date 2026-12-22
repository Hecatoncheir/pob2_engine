package engine

import (
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"math"
	"strings"
)

// Источники срабатываний задаются отдельно от частоты самих ударов.
// Интервал относится к подходящим событиям, до проверки запаса и перезарядки.
type grantedRule struct {
	input, element string
}

var grantedRules = map[string]grantedRule{
	hollowResonance:                                    {"", ""},
	engulfAction:                                       {"", ""},
	blackguardAction:                                   {"slamEventRate", ""},
	frenzyPillarAction:                                 {"spentFrenzyHitRate", ""},
	"ByrnabasTornadoColdPlayer":                        {"", "Cold"},
	"ByrnabasTornadoLightningPlayer":                   {"", "Lightning"},
	"ChayulaCloneBodySwapPlayer":                       {"keeperSacrificeRate", "Chaos"},
	"TriggeredElementalDischargeOnConsumeIgnitePlayer": {"consumedIgniteRate", "Fire"},
	"TriggeredBoneShrapnelOnPinPlayer":                 {"pinEventRate", "Physical"},
	"EternalScreamsPlayer":                             {"pinEventRate", "Physical"},
	"TriggeredAcceleratedGrowthOnDrenchPlayer":         {"drenchEventRate", "Physical"},
	"AnchorDropPlayer":                                 {"heavyStunEventRate", ""},
	"SmashToSmithereensPlayer":                         {"heavyStunEventRate", ""},
	"TriggeredImpalingBladeOnStunPlayer":               {"heavyStunEventRate", ""},
	sandDiskAction:                                     {"heavyStunEventRate", ""},
	"TriggeredFleshChunksOnKillPlayer":                 {"fragmentKillRate", ""},
	"TriggeredIceFragmentsOnHitPlayer":                 {"hitFrozenRate", ""},
	"TriggeredMoonbeamFromPowerChargePlayer":           {"powerHitRate", ""},
	"TriggeredCraterFromEnduranceChargePlayer":         {"enduranceSlamRate", ""},
	"TriggeredMountainsWakePlayer":                     {"mountainsWakeRate", ""},
	"TriggeredThunderousImpactPlayer":                  {"thunderImpactRate", ""},
	"ExplodingPoisonToadPlayer":                        {"poisonToadRate", ""},
	"TriggeredMoltenShowerPlayer":                      {"moltenShowerRate", ""},
	"IceFragmentsPlayer":                               {"fragmentLaunchRate", ""},
	"VividStampedePlayer":                              {"stagHitRate", ""},
}

func grantedAction(id string) (clientmeta.Chain, bool) {
	list := clientmeta.Actions(id)
	if len(list) != 1 || list[0].Unused || len(list[0].Root.Parts) == 0 {
		return clientmeta.Chain{}, false
	}
	if activeGuard(list[0].Root.ID) || list[0].Root.ID == blackguardAction {
		return list[0], true
	}
	_, ok := grantedRules[list[0].Root.ID]
	ok = ok && len(list[0].Root.Parts) == 1
	return list[0], ok
}

func (c *Calculator) prepareGrantedHit(m build.Model, r *calculation.Result, gem build.Gem, source string) bool {
	chain, ok := grantedAction(gem.ID)
	if !ok {
		return false
	}
	a := chain.Root
	rule := grantedRules[a.ID]
	p := a.Parts[0]
	if a.ID == "EternalScreamsPlayer" {
		r.Modifiers.Add("ExtraImpalesExtracted", modifier.Base, p.Value(gem.Level, "extract_up_to_X_additional_impale_stacks_on_hit"), source)
	}
	if rule.element != "" {
		element := strings.ToLower(rule.element)
		lo := p.Value(gem.Level, "spell_minimum_base_"+element+"_damage")
		hi := p.Value(gem.Level, "spell_maximum_base_"+element+"_damage")
		if lo <= 0 || hi < lo {
			return false
		}
		r.Stats["GrantedBaseAverage"] = (lo + hi) / 2
		addCritical(r, p.Critical[gem.Level]/100, source)
	} else if !c.grantedWeapon(m, r, gem, a, source) {
		return true
	}
	if m.Config["enemyUnique"].Value == "true" {
		r.Modifiers.Add("Damage", modifier.More, p.Value(gem.Level, "active_skill_damage_+%_final_vs_unique_enemies"), source)
	}
	r.Stats["GrantedEventLevel"] = float64(gem.Level)
	describeGranted(r, source, a.ID)
	return true
}

func (c *Calculator) grantedWeapon(m build.Model, r *calculation.Result, gem build.Gem, a clientmeta.Action, source string) bool {
	p := a.Parts[0]
	s := r.Stats
	if activeGuard(a.ID) {
		return c.guardWeapon(m, r, gem, a, source)
	}
	if a.Has("NonWeaponAttack") {
		addCritical(r, p.Critical[gem.Level]/100, source)
		for _, element := range []string{"physical", "cold", "fire", "lightning", "chaos"} {
			lo := p.Value(gem.Level, "main_hand_weapon_minimum_"+element+"_damage")
			hi := p.Value(gem.Level, "main_hand_weapon_maximum_"+element+"_damage")
			if hi > 0 {
				r.Modifiers.Add("AddedMin."+element, modifier.Base, lo, source)
				r.Modifiers.Add("AddedMax."+element, modifier.Base, hi, source)
			}
		}
	} else {
		w := c.held(m, "Weapon 1")
		if a.ID == hollowResonance {
			return hollowWeapon(r, w, gem, a, source)
		}
		if w.weapon == nil || w.unverified {
			missing(r, source, "Для дарованной атаки требуется оружие с известным базовым уроном в правой руке.")
			return false
		}
		s["WeaponPhysicalMin"], s["WeaponPhysicalMax"] = w.weapon.Min, w.weapon.Max
		addCritical(r, w.weapon.Crit, source)
	}
	s["AttackDamagePct"] = p.Damage[gem.Level] / 100
	grantedModifiers(r, p, gem.Level, source)
	return true
}

func grantedModifiers(r *calculation.Result, p clientmeta.Part, level int, source string) {
	for k, key := range map[string]string{
		"inflict_impale_X_times_on_hit":  "SupportImpales",
		"base_chance_to_poison_on_hit_%": "PoisonChance",
	} {
		if value := p.Value(level, k); value > 0 {
			r.Modifiers.Add(key, modifier.Base, value, source)
		}
	}
	if v := p.Value(level, "armour_break_fire_damage_%_dealt_as_armour_break"); v > 0 {
		r.Modifiers.Add("BreakFromFire", modifier.Base, v, source)
	}
	if v := p.Value(level, "active_skill_shock_chance_+%_final"); v != 0 {
		r.Modifiers.Add("ShockChance", modifier.More, v, source)
	}
}

func describeGranted(r *calculation.Result, source, id string) {
	switch id {
	case hollowResonance:
		assumption(r, source, "Критические попадания других умений персонажа запускают колокол. В обычной ротации дробный шанс накапливается до целого события. Волна тратит применение при срабатывании, даже если цель за пределом радиуса.")
	case "ByrnabasTornadoColdPlayer", "ByrnabasTornadoLightningPlayer":
		assumption(r, source, "Первый вихрь появляется в начале боя. Цель остаётся в зоне заданное время. Следующий вихрь заменяет предыдущий.")
	case "EternalScreamsPlayer":
		assumption(r, source, "Каждое обездвиживание обновляет одно окно ударов. Первый удар происходит через интервал, снятие эффекта прерывает серию.")
	case "TriggeredElementalDischargeOnConsumeIgnitePlayer":
		assumption(r, source, "При расходе поджога используется только огненная часть разряда. Соседние строки холода и молнии не суммируются.")
	default:
		assumption(r, source, "Проверяются заданные события с равным интервалом, начиная через один интервал от начала боя. По умолчанию внешних событий нет. Для разлетающихся снарядов задано одно попадание по основной цели.")
	}
}

type grantedClock struct {
	action                                  clientmeta.Action
	part                                    gemRite
	hit                                     *damageGroup
	stock                                   useStock
	period, next, delay, contact, tick, end float64
	projectileCount                         int
	chance                                  float64
	credit                                  remainder
	charge                                  int
	sprint                                  bool
}

func (p *rotationPlan) addGranted(m build.Model, r *calculation.Result, g *damageGroup) {
	c, _ := grantedAction(g.id)
	a := c.Root
	level := int(g.damage.Stats["GrantedEventLevel"])
	rule := grantedRules[a.ID]
	v := &grantedClock{action: a, part: gemRite{id: a.ID, part: a.Parts[0], level: level}, hit: g, charge: -1, chance: 1, projectileCount: 1, tick: math.Inf(1)}
	if specialPillar(a.ID) {
		g.pillar = newBladeSource(m, r, g, a, level)
	}
	v.buildDamage(rule.element)
	if g.pillar != nil {
		r.Stats[fmt.Sprintf("Group%dBladeHit", g.index)] = g.damage.Stats["AverageDamage"]
	}
	if g.damage.Stats["AverageDamage"] <= 0 {
		warn(r, gemSource(g.index, 1, m.Groups[g.index-1].Gems[0]), "Нет базового урона дарованного попадания этого уровня.")
		return
	}
	if activeGuard(a.ID) {
		p.addGuard(m, r, v)
		return
	}
	if a.ID == engulfAction {
		p.fight.gems.night.engulf.trigger = v
		p.groups = append(p.groups, g)
		return
	}
	stock := childAttack{hit: g}
	if !stock.prepareCooldown(a, level) {
		warn(r, "rotation.granted", "Неизвестны параметры перезарядки дарованного умения.")
		return
	}
	v.stock = stock.stock
	if a.ID == hollowResonance {
		p.prepareHollowBell(m, r, v)
		return
	}
	v.setup(m, c, rule)
	key := fmt.Sprintf("Group%dGranted", g.index)
	r.Stats[key+"Average"] = g.damage.Stats["AverageDamage"]
	r.Stats[key+"Cooldown"] = g.damage.Stats["Cooldown"]
	if specialPillar(a.ID) && v.period <= 0 {
		p.fight.gems.pillars.reactions = append(p.fight.gems.pillars.reactions, v)
		p.groups = append(p.groups, g)
		return
	}
	if v.period <= 0 || math.IsInf(v.period, 0) {
		diagnostic(r, "info", key, "Источник срабатывания за время боя отсутствует. Урон одного попадания показан отдельно.")
		return
	}
	r.Stats[key+"Period"] = v.period
	p.groups = append(p.groups, g)
	p.fight.gems.granted = append(p.fight.gems.granted, v)
}

func (v *grantedClock) buildDamage(element string) {
	g := v.hit
	g.automatic = true
	g.grantedAttack = element == ""
	d := g.damage
	if element == "" {
		if v.action.Parts[0].Has("global_always_hit") {
			d.Stats["HitChance"] = 100
		}
		g.damage = partDamage(d, v.action, v.part.level)
		return
	}
	scope := native.HitScope("spell", strings.ToLower(element))
	scope["area"] = v.action.Has("Area")
	crit, bonus := native.CriticalStats(d.Mods, scope)
	avg := d.Mods.Resolve("Damage", scope).Apply(d.Stats["GrantedBaseAverage"], modifier.Exact) * (1 + crit*bonus/10000)
	g.damage.Stats = map[string]float64{"HitChance": 100, "CritChance": crit, "CritBonus": bonus, "AverageDamage": avg, element + "Average": avg, "HitDPS": avg}
	g.damage.Target = singleTarget(d.Target)
}

func (v *grantedClock) setup(m build.Model, c clientmeta.Chain, rule grantedRule) {
	val := v.part.value
	if rule.input == "" {
		v.setupTornado(m, c)
		return
	}
	rate := configured(m, rule.input, 0)
	if rate <= 0 {
		return
	}
	v.period = 1 / rate
	v.next = v.period
	v.delay = (val("base_skill_detonation_time") + val("support_explosive_growth_explosion_delay_X_ms") + val("skill_unscalable_fall_time_ms")) / 1000
	v.projectileCount = int(min(max(1, val("base_number_of_projectiles")), configured(m, "grantedProjectilesOnTarget", 1)))
	switch c.Root.ID {
	case sandDiskAction:
		quality := m.Groups[v.hit.index-1].Gems[0].Quality
		ms := val(sandDiskDuration) + c.Root.QualityBonus(quality, sandDiskDuration)
		v.contact = max(0, v.hit.damage.Mods.Resolve("SkillDuration", nil).Apply(ms/1000, modifier.Exact))
	case "EternalScreamsPlayer":
		v.contact = configured(m, "pinEventDuration", 0)
	case "TriggeredMoonbeamFromPowerChargePlayer":
		v.charge = power
		v.delay = val("wolf_lunar_blessing_beam_attack_delay_ms") / 1000
		v.projectileCount = int(min(1+val("wolf_lunar_blessing_beam_attack_extra_beams_to_trigger"), configured(m, "grantedProjectilesOnTarget", 1)))
	case "TriggeredCraterFromEnduranceChargePlayer":
		v.charge = endurance
		v.projectileCount = int(min(val("support_fissure_on_landing_create_X_fissures_on_impact"), configured(m, "grantedProjectilesOnTarget", 1)))
	case "ExplodingPoisonToadPlayer":
		quality := v.hit.gemQuality(m)
		v.chance = (val("trigger_toad_spawn_chance_%") + c.Root.QualityBonus(quality, "trigger_toad_spawn_chance_%")) / 100
	case "AnchorDropPlayer":
		if m.Config["enemyRare"].Value != "true" && m.Config["enemyUnique"].Value != "true" {
			v.period = 0
		}
	case "TriggeredThunderousImpactPlayer":
		v.sprint = m.Config["sprintedRecently"].Value == "true"
	case "VividStampedePlayer":
		v.projectileCount = int(min(val("vivid_stag_cascade_number_of_damaging_areas"), configured(m, "grantedProjectilesOnTarget", 1)))
	}
}

func (v *grantedClock) setupTornado(m build.Model, c clientmeta.Chain) {
	if len(c.Linked) != 1 || len(c.Linked[0].Parts) != 1 {
		return
	}
	ms := c.Linked[0].Parts[0].Value(v.part.level, "base_cooldown_modifiable_repeat_interval_ms")
	rate := v.hit.damage.Mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact)
	if rate <= 0 || ms <= 0 {
		return
	}
	v.period = ms / 1000 / rate
	length := sequenceDuration(v.hit, v.part.part, v.part.level)
	v.contact = min(length, configured(m, "twisterContact", length))
}

func (t *gemTimeline) grantedBoundary(limit float64) float64 {
	for _, v := range t.granted {
		limit = min(limit, v.next, v.tick)
	}
	return limit
}

func (f *fight) grantedEvents() {
	for _, v := range f.gems.granted {
		if f.now+timeEpsilon >= v.next {
			v.next += v.period
			v.trigger(f)
		}
		if f.now+timeEpsilon >= v.tick {
			v.pulse(f)
		}
	}
}

func (v *grantedClock) trigger(f *fight) {
	if v.part.id == "EternalScreamsPlayer" && v.contact <= 0 {
		return
	}
	if v.credit.take(v.chance) < 1 {
		return
	}
	s := v.hit.damage.Stats
	if s["Cooldown"] > 0 {
		v.stock.refill(f.now, s)
		if v.stock.stock == 0 {
			f.gems.add("GrantedCooldownBlocked", 1)
			return
		}
	}
	if v.charge >= 0 && f.charges.consume(v.hit, v.charge, 1) == 0 {
		f.gems.add("GrantedChargeMissing", 1)
		return
	}
	if s["Cooldown"] > 0 {
		v.stock.take(f.now, s)
	}
	v.hit.uses++
	v.fire(f)
}

func (v *grantedClock) fire(f *fight) {
	val := v.part.value
	switch v.part.id {
	case blackguardAction, frenzyPillarAction:
		f.createPillars(v.hit, 1)
		return
	case "ByrnabasTornadoColdPlayer", "ByrnabasTornadoLightningPlayer":
		v.end = min(f.seconds, f.now+v.contact)
		v.tick = f.now
		return
	case "EternalScreamsPlayer":
		if (math.IsInf(v.tick, 1) || v.end <= f.now) && v.tick > f.now+timeEpsilon {
			v.tick = f.now + val("active_skill_damage_tick_interval_ms")/1000
		}
		v.end = f.now + v.contact
		return
	case sandDiskAction:
		v.end = f.now + v.contact
		v.tick = f.now
		return
	case "TriggeredThunderousImpactPlayer":
		f.gains.shocked.start(f.now, f.seconds, val("base_skill_effect_duration"), 1)
		if v.sprint {
			f.extraStrike(v.hit, val("slam_aftershocks_+_if_sprinted_recently"))
		}
	}
	for i := range v.projectileCount {
		at := f.now + v.delay + float64(i)*val("wolf_lunar_blessing_beam_attack_delay_between_beams_ms")/1000
		if at > f.seconds+timeEpsilon {
			continue
		}
		f.queueAttack(scheduledAttack{hit: v.hit, at: at, factor: 1})
	}
}

func (v *grantedClock) pulse(f *fight) {
	step := (v.part.value("archon_of_chayula_tornado_attack_interval_ms") + v.part.value("active_skill_damage_tick_interval_ms") + v.part.value("sand_disk_hit_frequency_ms")) / 1000
	if step <= 0 || f.now >= v.end-timeEpsilon {
		v.tick = math.Inf(1)
		return
	}
	f.extraStrike(v.hit, 1)
	v.tick += step
}
