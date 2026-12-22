package engine

import (
	"fmt"
	"maps"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

const bloodiedBlade = "ChannelledBloodiedBladePlayer"

type attackSeries struct {
	terrain                                           *terrainAttack
	sequence                                          *weaponSequence
	volley                                            volleyState
	form                                              *formSeries
	spearfield                                        *spearfieldContact
	siphonLanded, extraObject                         remainder
	sundering                                         sunderingBlast
	bats                                              batStormSeries
	follow                                            *followup
	final                                             clientmeta.Part
	finalHits, knives                                 float64
	blood                                             *native.BleedSeries
	charged                                           float64
	id                                                string
	part, other                                       clientmeta.Part
	level                                             int
	ratio, finalSpeed, secondaryHits, secondaryDamage float64
	primed, stunned, unique                           bool
	nearby, spread, spikeEvery                        int
	spikes                                            []float64
	wallDelay, segments                               float64
	slam                                              bool
}

func attackRule(effect string) bool {
	switch effect {
	case cycloneAction, arcticCyclone, shatteringSpite, spearfieldHazard, bonespearHazard, batwingBrumeAction, "LeapSlamPlayer", "RainOfArrowsPlayer", "FreezingSalvoPlayer":
		return true
	case "EarthquakePlayer", "StormcallerArrowPlayer", "ExplosiveSpearPlayer", "EngagePlayer", "DisengagePlayer", "FangsOfFrostPlayer", "EscapeShotPlayer", "LightningSpearPlayer":
		return true
	case "FlickerStrikePlayer", "SpiralVolleyPlayer", "KillingPalmPlayer", "CullTheWeakPlayer", crushingFearAction, elementalSiphonAction:
		return true
	case "StormWavePlayer", "WhirlingAssaultPlayer", "GaleStrikePlayer", "TempestFlurryPlayer", "RakePlayer":
		return true
	case skewerAction, sandScourAction, bloodiedBlade, "Melee1HAxePlayer", "FallingThunderPlayer", "LightningRodPlayer", "PerforatePlayer":
		return true
	case "ShadowAssaultPlayer", "ViperStrikePlayer", "BladeOfNightPlayer":
		return true
	case "ArmourBreakerPlayer", "SunderPlayer", "BoneshatterPlayer", "BoneshatterShockwavePlayer", "EarthshatterPlayer", "EarthshatterSpikePlayer",
		"RollingSlamFirstSlamPlayer", "RollingSlamSecondSlamPlayer", "IceStrikePlayer", "IceStrikeThirdAttackPlayer",
		"IceShotPlayer", "LightningArrowPlayer", "VaultingImpactPlayer", "WaveOfFrostPlayer", "ShieldWallPlayer":
		return true
	}
	return clientmeta.FormAttack(effect) || hasWeaponSequence(effect) || clientmeta.SunderingExplosion(effect)
}

func usesSeries(choice clientmeta.Attack) bool {
	b := basicLoadouts[choice.Weapon]
	return attackRule(choice.Effect) || b.paired() || choice.Weapon == "sword_shield" || choice.Weapon == "one_hand_sword" || choice.Weapon == "two_hand_sword" || choice.Effect == "SpearThrowPlayer"
}

func (g *damageGroup) prepareSeries(m build.Model, r *calculation.Result) {
	choices := clientmeta.Attacks(g.id)
	index := max(1, g.variant) - 1
	if index >= len(choices) || !usesSeries(choices[index]) {
		return
	}
	gem := m.Groups[g.index-1].Gems[0]
	if level := g.damage.Stats["EffectiveGemLevel"]; level > 0 {
		gem.Level = int(level)
	}
	parts := clientmeta.Actions(g.id)[0].Root.Parts
	enabled := func(k string) bool { return m.Config[k].Value == "true" }
	a := &attackSeries{id: choices[index].Effect, level: gem.Level, primed: enabled("enemyPrimedForStun"),
		stunned: enabled("enemyHeavyStunned"), unique: enabled("enemyUnique"),
		nearby: int(configured(m, "nearbyEnemies", 0)), spikeEvery: int(configured(m, "spikeDetonateEvery", 0)),
		segments: configured(m, "wallSegments", 1), slam: enabled("wallSlam")}
	if a.id == "WhirlingBladesPlayer" || a.id == "EtherealKnivesPlayer" {
		a.knives = clientmeta.Actions(g.id)[0].Root.QualityBonus(g.gemQuality(m), "base_number_of_projectiles")
	}
	a.selectPart(parts)
	if a.part.Damage[gem.Level] <= 0 {
		warn(r, "attack.parts", "Для выбранной части атаки нет параметров этого уровня.")
		return
	}
	if clientmeta.BasicAttack(a.id) && a.id != "Melee1HAxePlayer" {
		g.prepareBasic(m, r, a, parts)
		return
	}
	if !a.prepareCombo(r, parts) {
		return
	}
	g.setupSeries(m, r, gem, choices[index], a, parts)
}

func (a *attackSeries) selectPart(parts []clientmeta.Part) {
	for i, p := range parts {
		if p.ID != a.id {
			continue
		}
		a.part = p
		if i+1 < len(parts) {
			a.other = parts[i+1]
		}
	}
}

func (a *attackSeries) prepareCombo(r *calculation.Result, parts []clientmeta.Part) bool {
	if a.id == "TempestFlurryPlayer" {
		if len(parts) != 3 || parts[1].Damage[a.level] <= 0 || parts[2].Damage[a.level] <= 0 {
			warn(r, "attack.parts", "Для третьего или завершающего удара нет данных этого уровня.")
			return false
		}
		a.final = parts[2]
		assumption(r, "attack.combo", "Принята непрерывная серия из четырёх применений. Третье даёт три попадания. Для шока расчёт учитывает отдельную силу завершающего удара. Урон стихий усреднён по серии.")
	}
	return true
}

func (g *damageGroup) setupSeries(m build.Model, r *calculation.Result, gem build.Gem, choice clientmeta.Attack, a *attackSeries, parts []clientmeta.Part) {
	if g.specialSeries(m, r, gem, choice, a, parts) {
		return
	}
	a.ratio = a.other.Damage[gem.Level] / a.part.Damage[gem.Level]
	a.wallDelay = configured(m, "wallBreakDelay", a.part.Stats["base_skill_effect_duration"]/1000)
	if choice.Weapon == "dagger" {
		g.prepareBlades(m, r, a)
	}
	g.series = a
	if a.id == elementalSiphonAction {
		g.damage.Target.HitsPerUse = 1
		return
	}
	if a.id == crushingFearAction {
		g.prepareCrushingFear(m)
		return
	}
	if a.id == bloodiedBlade {
		a.blood = &native.BleedSeries{}
		assumption(r, "attack.bloodied", "Оба взмаха направлены на одну цель. Взрыв рассчитывается при затрате заряда ярости или при парировании цели, с одним взрывом за применение.")
	}
	if a.id == "PerforatePlayer" {
		g.preparePerforate(m, r, parts, gem)
	}
	if a.id == "LightningRodPlayer" {
		a.spread = int(min(a.part.Stats["lightning_rod_number_of_chains_allowed"], configured(m, "rodChains", 0)))
		assumption(r, "attack.rod", "Вспышка при приземлении и заданные цепные разряды отнесены к моменту попадания. Без настройки цепей учитывается только приземление и шанс второй вспышки.")
	}
	if a.id == "FallingThunderPlayer" {
		assumption(r, "attack.thunder", "По основной цели учитывается удар. Снаряды от потраченных зарядов рассчитаны отдельно по соседним противникам, по одному на цель.")
	}
	if clientmeta.FormAttack(a.id) {
		g.prepareForm(m, r)
		return
	}
	a.setupSequence(m, g, r, parts)
	a.setupVolley(m, r)
	a.configure(g, r)
	a.setupFollowup(g, r, gem, clientmeta.Actions(g.id)[0].Root)
}

func (a *attackSeries) configure(g *damageGroup, r *calculation.Result) {
	s := g.damage.Stats
	switch a.id {
	case "ArmourBreakerPlayer", "ResonatingShieldPlayer":
		s["BaseArmourBreak"] = a.part.Values[a.level]["apply_X_armour_break_on_hit"]
	case "SunderPlayer":
		assumption(r, "attack.sunder", "Раскол задевает основную цель волной один раз. Ударные волны по соседним противникам в её DPS не входят.")
	case "IceStrikePlayer":
		a.finalSpeed = 1 + a.other.Stats["supplementary_stat_container_attack_speed_+%_final"]/100
		assumption(r, "attack.combo", "При непрерывной серии каждый третий ледяной удар медленнее и сильнее. Прерывания серии при смене цели не моделируются.")
	case "IceShotPlayer":
		a.spread = min(a.nearby, int(a.other.Stats["base_number_of_projectiles"]))
		s["FreezeMultiplier"] = 1 + a.part.Stats["active_skill_hit_damage_freeze_multiplier_+%_final"]/100
	case "LightningArrowPlayer":
		targets := int(a.part.Values[a.level]["lightning_arrow_maximum_number_of_extra_targets"])
		a.spread = min(a.nearby, targets*(1+int(a.other.Stats["number_of_chains"])))
	case "EscapeShotPlayer", "FangsOfFrostPlayer":
		s["FreezeMultiplier"] = 1 + s["ColdHitFreezePct"]/100
		jumpSpeed(s, a.part.Stats["skill_minimum_use_time_ms"])
	case "VaultingImpactPlayer":
		limit := 1000 / a.part.Stats["skill_minimum_use_time_ms"]
		s["Speed"] = min(s["Speed"], limit)
		s["UsesPerSecond"] = min(s["UsesPerSecond"], limit)
		s["HitDPS"] = s["AverageDamage"] * s["UsesPerSecond"] * s["HitChance"] / 100
		s["HitDPSBeforeAccuracy"] = s["AverageDamage"] * s["UsesPerSecond"]
	case "WaveOfFrostPlayer":
		s["FreezeMultiplier"] = 1 + a.part.Values[a.level]["active_skill_hit_damage_freeze_multiplier_+%_final"]/100
	case "ShieldWallPlayer":
		assumption(r, "attack.wall", "Учитывается заданное число участков стены. Без раннего разрушения участок взрывается при окончании действия или замене стены.")
	case "EarthshatterSpikePlayer", "RollingSlamSecondSlamPlayer", "BoneshatterShockwavePlayer", "IceStrikeThirdAttackPlayer":
		assumption(r, "attack.variant", "Выбрана отдельная часть атаки. Показан её вклад при выполнении условий срабатывания без добавления первого удара.")
	}
	if a.id == "LightningArrowPlayer" || a.id == "IceShotPlayer" {
		assumption(r, "attack.spread", "Дополнительные цели считаются отдельными противниками с такой же защитой. Урон по ним показан отдельно от DPS основной цели.")
	}
}

func secondaryStats(d native.SkillDamage, element string, conversion, factor float64) map[string]float64 {
	s := d.Stats
	lo, hi := addedRange(d.Mods, "physical")
	base := (s["WeaponPhysicalMin"] + s["WeaponPhysicalMax"] + lo + hi) / 2
	factor *= rules.Number("critical_factor", s["CritChance"], s["CritBonus"])
	result := map[string]float64{"HitChance": s["HitChance"], "CritChance": s["CritChance"], "CritBonus": s["CritBonus"]}
	for _, part := range []string{"physical", "cold", "lightning", "fire", "chaos"} {
		low, high := addedRange(d.Mods, part)
		raw := (low + high) / 2
		switch part {
		case "physical":
			raw = base * (1 - conversion)
		case element:
			raw += base * conversion
		}
		if raw <= 0 {
			continue
		}
		mods := d.Mods.Resolve("Damage", native.HitScope("projectileAttack", part))
		damage := mods.Apply(raw, modifier.Exact) * factor
		result[damageMetric(part)] = damage
		result["AverageDamage"] += damage
	}
	return result
}

// Дополнительная конверсия осколка или разряда относится к исходному урону оружия.
func (a *attackSeries) projectile(g *damageGroup, factor float64) {
	if a.spread == 0 {
		return
	}
	d := g.damage
	element := "Cold"
	if a.id == "LightningArrowPlayer" || a.id == "FallingThunderPlayer" || a.id == "LightningSpearPlayer" {
		element = "Lightning"
	}
	s := d.Stats
	converted := min(100, s["ConversionPct"]+a.other.Stats["active_skill_base_physical_damage_%_to_convert_to_"+strings.ToLower(element)])
	damage := secondaryStats(d, strings.ToLower(element), converted/100, a.ratio*factor)
	// Стрела должна попасть, инициируя отдельную проверку попадания по соседу.
	chance := s["HitChance"] / 100
	origin := chance
	if a.id == "FallingThunderPlayer" {
		origin = 1
	}
	a.secondaryHits += float64(a.spread) * origin * chance
	d.Stats = damage
	d.Target.HitsPerUse = 1
	a.secondaryDamage += d.Calculate(float64(a.spread)*origin, nil).Hits
}

func (g *damageGroup) attackTime() float64 {
	if g.basic != nil && g.basic.swordStrike != nil {
		return g.swordStrikeTime()
	}
	if g.cyclone == nil && g.basic != nil && g.basic.otherHand(g.uses) {
		return 1 / g.basic.off.Stats["Speed"]
	}
	if seconds := g.damage.Stats["TotemPlacementSeconds"]; seconds > 0 {
		return seconds
	}
	if g.drill != nil {
		return g.drill.period(g)
	}
	if g.blades != nil {
		return g.blades.stepTime(g)
	}
	if rate := g.damage.Stats["BoltFiringRate"]; rate > 0 {
		return 1 / rate
	}
	return g.comboTime()
}

func (g *damageGroup) comboTime() float64 {
	cast := 1 / g.damage.Stats["Speed"]
	if g.series != nil && g.series.id == "TempestFlurryPlayer" {
		return cast / g.series.tempestTime(int(g.uses))
	}
	if g.series != nil && g.series.finalSpeed > 0 && int(g.uses)%3 == 2 {
		return cast / g.series.finalSpeed
	}
	return cast
}

func (f *fight) deliverAttack(g *damageGroup, factor float64) {
	if g.kinetic != nil {
		f.strikeOnce(g, factor)
		return
	}
	if g.shattering != nil {
		f.shatterLances(g, factor)
		return
	}
	if g.timing != nil {
		f.releaseTimed(g, factor)
		return
	}
	if g.basic != nil {
		f.basicStrike(g, factor)
		return
	}
	if g.grenade != nil {
		f.launch(g, factor)
		return
	}
	if g.damage.Stats["GrenadeDetonator"] > 0 {
		f.explodeGrenades(true)
		f.igniteOil()
	}
	if g.shot != nil {
		f.fireBolt(g, factor)
		return
	}
	if g.crystals != nil {
		f.placeCrystals(g, factor)
		return
	}
	if g.pulses != nil {
		f.beginPulses(g, factor)
		return
	}
	a := g.series
	if a == nil {
		f.strikeOnce(g, factor)
		return
	}
	if a.form != nil {
		f.formStrike(g, factor)
		return
	}
	f.seriesStrike(g, a, factor)
}

func (f *fight) rodBursts(g *damageGroup, a *attackSeries, factor float64) {
	bursts := a.spread + int(g.proc.take(g.damage.Stats["RodExtraBurstChance"]/100))
	for range bursts {
		f.extraStrike(g, factor)
		a.secondaryHits++
	}
}

func (f *fight) seriesStrike(g *damageGroup, a *attackSeries, factor float64) {
	if clientmeta.SunderingExplosion(a.id) {
		f.sunderingStrike(g, factor)
		return
	}
	if a.sequence != nil {
		f.weaponSequence(g, a, factor)
		return
	}
	switch a.id {
	case batwingBrumeAction:
		f.spawnBatStorm(g, factor)
		return
	case elementalSiphonAction:
		f.elementalSiphonStrike(g, factor)
		return
	case crushingFearAction:
		f.crushingFearStrike(g, factor)
		return
	case spearfieldHazard, bonespearHazard:
		f.scheduleSpearfield(g, factor)
		return
	case "RainOfArrowsPlayer":
		f.launchRain(g, a, factor)
		return
	case "FreezingSalvoPlayer":
		f.fireSalvo(g, a, factor)
		return
	}
	if a.id == "LightningRodPlayer" {
		f.rodBursts(g, a, factor)
	}
	switch a.id {
	case "TempestFlurryPlayer":
		f.tempestStrike(g, factor)
		return
	case bloodiedBlade:
		f.bloodiedStrike(g, factor)
		return
	case "IceStrikePlayer", "RollingSlamFirstSlamPlayer", "RollingSlamSecondSlamPlayer", "BoneshatterShockwavePlayer":
		factor = f.seriesFactor(g, a, factor)
	case "ShieldWallPlayer":
		f.placeWall(g, factor)
		return
	case "FallingThunderPlayer":
		if a.charged > 0 {
			a.projectile(g, factor*a.charged)
		}
	case "LightningSpearPlayer":
		a.spear(f, g, factor)
	case "IceShotPlayer", "LightningArrowPlayer":
		a.projectile(g, factor)
	}
	if a.id == "IceStrikePlayer" && int(g.uses)%3 == 0 {
		f.finalStrike(g, factor)
	} else {
		f.strikeOnce(g, factor)
	}
	a.after(f, g, factor)
	if a.follow != nil {
		f.scheduleAttack(g, factor)
	}
}

func (f *fight) seriesFactor(g *damageGroup, a *attackSeries, factor float64) float64 {
	switch a.id {
	case "IceStrikePlayer":
		if int(g.uses)%3 == 0 {
			factor *= a.ratio
			a.secondaryHits++
		}
	case "RollingSlamFirstSlamPlayer":
		f.strikeOnce(g, factor)
		factor *= a.ratio
		a.secondaryHits++
		if a.stunned {
			factor *= 1 + a.other.Stats["active_skill_damage_+%_final_against_heavy_stunned_enemies"]/100
		}
	case "RollingSlamSecondSlamPlayer":
		if a.stunned {
			factor *= 1 + a.part.Stats["active_skill_damage_+%_final_against_heavy_stunned_enemies"]/100
		}
	case "BoneshatterShockwavePlayer":
		if a.unique {
			factor *= 1 + a.part.Stats["boneshatter_damage_+%_final_if_created_from_unique"]/100
		}
	}
	return factor
}

func (a *attackSeries) after(f *fight, g *damageGroup, factor float64) {
	switch a.id {
	case "EarthshatterPlayer":
		a.placeSpike(f, g)
	case "BoneshatterPlayer":
		if !a.primed {
			return
		}
		if a.unique {
			factor *= 1 + a.other.Stats["boneshatter_damage_+%_final_if_created_from_unique"]/100
		}
		chance := g.damage.Stats["HitChance"] / 100
		a.secondaryHits += chance
		// Волна не даёт второй комплект зарядов за то же оглушение.
		f.extraStrike(g, factor*a.ratio*chance)
	case "VaultingImpactPlayer":
		if f.now < f.control.dazedUntil && f.now >= f.stance.until && g.damage.Stats["HitChance"] > 0 {
			s := a.other.Stats
			f.stance = brokenStance{until: f.now + clientmeta.Hazards().DazeSeconds, remaining: int(s["broken_stance_hit_limit"] + g.damage.Stats["QualityStanceHits"]), amount: g.damage.Stats["PhysicalAverage"] * factor * s["exploit_debuff_attack_damage_to_convert_to_magnitude_%"] / 100}
			f.consumeDaze()
		}
	}
}

func (f *fight) extraStrike(g *damageGroup, factor float64) {
	if g.companion != nil {
		if g.strikes == 0 {
			g.firstHit = f.now
		}
		g.lastHit = f.now
		g.strikes++
		g.weight += factor
		f.recordStrike(g, factor)
		return
	}
	before := f.charges.primed
	f.charges.primed = false
	f.strikeOnce(g, factor)
	f.charges.primed = before
}

type brokenStance struct {
	until, amount float64
	remaining     int
}

func (f *fight) applyStance(g *damageGroup) {
	b := &f.stance
	if b.remaining <= 0 || f.now >= b.until {
		return
	}
	if chance, ok := g.damage.Stats["HitChance"]; ok && chance <= 0 {
		return
	}
	if g.damage.Stats["AverageDamage"] <= 0 {
		return
	}
	g.damage.Stats = maps.Clone(g.damage.Stats)
	g.damage.AddFixedPhysical(b.amount)
	g.stanceBonus += b.amount
	b.remaining--
}

func (a *attackSeries) report(s map[string]float64, g *damageGroup, seconds float64) {
	prefix := fmt.Sprintf("Group%d", g.index)
	s[prefix+"Followups"] = a.secondaryHits
	if a.form != nil {
		a.form.report(s, prefix)
	}
	if a.finalHits > 0 {
		s[prefix+"FinalStrikes"] = a.finalHits
	}
	s["FollowupHits"] += a.secondaryHits
	s["NearbyTargetDPS"] += a.secondaryDamage / seconds
	s["AttackAttempts"] += g.strikes * g.damage.Target.HitsPerUse
	s["ExpectedAttackHits"] += g.support.extraHits + g.strikes*g.damage.Target.HitsPerUse*g.damage.Stats["HitChance"]/100
}

func freezeRank(m build.Model) int {
	switch {
	case m.Config["enemyUnique"].Value == "true":
		return 3
	case m.Config["enemyRare"].Value == "true":
		return 2
	case opponentKind(m.Config["enemyProfile"].Value) == "magic":
		return 1
	default:
		return 0
	}
}

func (p *rotationPlan) prepareCold(m build.Model, r *calculation.Result) {
	enabled := p.fight.ice.group != nil || p.fight.frost.mark.expires > 0
	for _, g := range p.manual {
		if g.setupFreeze(m) {
			enabled = true
		}
	}
	if !enabled || p.fight.frost.threshold > 0 || m.Config["freezeRate"].Value != "" {
		return
	}
	missing(r, "freezeThreshold", "Для накопления заморозки укажите порог цели или включите оценку.")
}

func (g *damageGroup) setupFreeze(m build.Model) bool {
	if g.series == nil || g.damage.Stats["FreezeMultiplier"] == 0 {
		return g.damage.Stats["ChaosAverage"] > 0 && (g.bonus("ChaosFreeze") > 0 || g.bonus("Unravelling") > 0)
	}
	g.damage.Stats["FreezeMultiplier"] *= g.damage.Mods.Resolve("FreezeBuildup", nil).Apply(1, modifier.Exact)
	if b := g.series.follow; b != nil {
		b.normal.damage.Stats["FreezeMultiplier"] = g.damage.Stats["FreezeMultiplier"]
	}
	if g.series.id == "WaveOfFrostPlayer" {
		g.damage.Stats["FreezeReadyPct"] = clientmeta.Hazards().PrimedFreeze[freezeRank(m)]
	}
	return true
}

func (f *fight) bloodiedStrike(g *damageGroup, factor float64) {
	a := g.series
	charged := f.charges.pools[frenzy].current >= 1 && f.charges.consume(g, frenzy, 1) > 0
	f.strikeOnce(g, factor)
	f.strikeOnce(g, factor)
	a.secondaryHits++
	if !charged && f.parriedChance <= 0 {
		return
	}
	f.consumedParry(g, f.parriedChance)
	f.parriedChance = 0
	f.resolveStrike(g, factor*a.ratio, 100, 0)
	a.secondaryHits++
}

func (g *damageGroup) specialSeries(m build.Model, r *calculation.Result, gem build.Gem, choice clientmeta.Attack, a *attackSeries, parts []clientmeta.Part) bool {
	switch {
	case swordStrike(a.id):
		g.prepareSwordStrike(m, r, a)
	case a.id == batwingBrumeAction:
		g.prepareBatwing(m, r, a)
	case clientmeta.SunderingExplosion(a.id):
		g.prepareSundering(m, choice, a)
	case a.id == spearfieldHazard || a.id == bonespearHazard:
		g.series = a
		g.prepareSpearfield(m, r, parts[0])
	case a.id == shatteringSpite:
		g.prepareShattering(m, r, gem, a)
	case isCyclone(a.id):
		g.prepareCyclone(m, r, a, parts)
	default:
		return false
	}
	return true
}
