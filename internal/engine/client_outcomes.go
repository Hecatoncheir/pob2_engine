package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

// В контрольной копии без узла остаётся то же событие с базовой величиной.
func combatInputs(m build.Model) bool {
	for _, k := range []string{"baseThorns", "baseChains", "incomingDuration", "enemyRegen", "enemyLifeLeech", "enemyRecharge", "enemyCritChance", "pinSeconds", "baseWard", "bloodLossOnKill", "minionHitSize", "incomingDot", "baseGlory", "baseTotemSpeed", "blockStun"} {
		if m.Config[k].Value != "" {
			return true
		}
	}
	return false
}

// Состояния, начавшиеся одновременно, не складывают время бездействия.
func openingDisables(m build.Model, r *calculation.Result, flags native.Conditions) {
	if flags == nil {
		return
	}
	c := clientScenario{m: m, s: r.Stats, mods: r.Modifiers, flags: flags}
	delay := 0.
	for _, name := range []string{"Electrocute", "Freeze", "LightStun"} {
		if !flags["incoming"+name] || c.has(name+"Immune") {
			continue
		}
		v := c.apply("Incoming"+name+"Duration", c.input("incomingDuration"))
		if name == "LightStun" {
			if c.has("SprintDiscipline") {
				continue
			}
			v *= 1 - c.chance("StunAvoidance")
		}
		delay = max(delay, v)
	}
	if flags["isBlocked"] {
		delay = max(delay, c.input("blockStun")/max(.01, c.apply("BlockRecovery", 1)))
	}
	if delay > 0 {
		r.Stats["RotationDisabledSeconds"] = min(delay, configured(m, "rotationSeconds", 10))
	}
}

func (c clientScenario) consequences() {
	c.incomingDamage()
	c.bloodAndRetaliation()
	c.targetHealth()
	c.otherTargets()
	c.summonSeries()
	c.buffSeries()
}

func (c clientScenario) incomingDamage() {
	s := c.s
	if !c.has("EnemyCannotCrit") && c.input("enemyCritChance") > 0 {
		s["EnemyCriticalChance"] = min(100, c.input("enemyCritChance"))
		s["SeriesEnemyCritBonus"] = c.input("enemyCritBonus")
	}
	if !c.has("PinDisable") && c.input("pinSeconds") > 0 {
		s["EnemyActionsDuringPin"] = min(c.seconds, c.input("pinSeconds")) * c.input("enemyActionsPerSecond")
	}
	if c.input("incomingDot") == 0 {
		return
	}
	duration := c.seconds
	for _, pair := range [][2]string{{"incomingIgnite", "Ignite"}, {"incomingBleeding", "Bleed"}, {"incomingPoison", "Poison"}} {
		if active, known := s["Incoming"+pair[1]+"Duration"]; c.flags[pair[0]] && known {
			duration = min(duration, active)
		}
	}
	start, rest := c.input("incomingDot"), c.input("incomingDot")
	if c.has("DotTransition") {
		start = s["IncomingDotDPS"]
		rest *= 1.5
	}
	s["IncomingDotSeconds"] = duration
	s["IncomingDotFirstRate"], s["IncomingDotLaterRate"] = start, rest
	s["IncomingDotTotal"] = start*min(1, duration) + rest*max(0, duration-1)
}

// Для одной цели используем среднюю скорость потери здоровья. Добивание
// требует попаданий. Снятие здоровья первым ударом не является уроном.
func (c clientScenario) targetHealth() {
	s := c.s
	if !c.has("EnemyLeechImmune") && c.input("enemyLifeLeech") > 0 {
		s["EnemyLifeLeeched"] = c.input("enemyLifeLeech")
	}
	if !c.has("StopEnemyRecharge") && c.input("enemyRecharge") > 0 {
		s["EnemyShieldPerSecond"] = c.input("enemyRecharge")
	}
	life := configured(c.m, "enemyCurrentLife", c.input("enemyMaxLife"))
	if life <= 0 || s["FullDPS"] <= 0 {
		return
	}
	opening := (s["OpeningLifeRemovedMin"] + s["OpeningLifeRemovedMax"]) / 2
	net := s["FullDPS"] + s["RetaliationDPS"] + s["CorruptedBloodLossPerSecond"] - s["EnemyLifePerSecond"] - s["EnemyShieldPerSecond"] - s["EnemyLifeLeeched"]/c.seconds
	s["TargetNetDPS"] = net
	threshold := 0.
	if s["FullHitDPS"] > 0 {
		threshold = s["CullLifeThreshold"]
	}
	left := max(0, life-opening-net*c.seconds)
	if left <= threshold {
		left = 0
	}
	s["TargetLifeAfterRotation"] = min(max(life, c.input("enemyMaxLife")), left)
	if net > 0 {
		s["EstimatedTargetSeconds"] = max(0, life-opening-threshold) / net
	}
}

// Дополнительные попадания не переносятся на основную цель. Для разветвлений
// и пронзания это верхняя оценка при наличии целей на траектории.
func (c clientScenario) otherTargets() {
	s := c.s
	// Убийство на кровавой земле относится к другому эффекту.
	if s["HeraldBloodExplosionPct"] > 0 && c.input("bloodLossOnKill") > 0 && c.input("baseKills") >= 1 {
		s["HeraldBloodLossDamage"] = c.input("bloodLossOnKill") * s["HeraldBloodExplosionPct"] / 100
		s["HeraldBloodExplosionAverage"] = s["HeraldBloodBaseAverage"] + s["HeraldBloodLossDamage"]
		if c.input("nearbyEnemies") > 0 {
			s["NearbyPhysicalExplosionDamage"] += math.Floor(c.input("baseKills")) * s["HeraldBloodExplosionAverage"]
		}
	}
	c.queenHeraldExplosion()
	n := c.input("nearbyEnemies")
	if n == 0 {
		return
	}
	if c.flags["projectileSkill"] {
		count := max(1, s["ExpectedProjectiles"]) - 1 + s["ArrowPierces"] + s["ExpectedChains"] + s["ExpectedForkProjectiles"]
		s["SecondaryHitCapacity"] = min(n*c.input("baseHits"), count*c.input("baseHits")+s["PierceOnBrokenArmour"])
	}
	c.nearbyExplosions(n)
	if s["IgniteSpreadRemaining"] > 0 {
		s["SpreadIgniteDamage"] = s["IgniteDPS"] * min(c.seconds, s["IgniteSpreadRemaining"]) * n
	}
}

func (c clientScenario) buffSeries() {
	s := c.s
	if c.flags["usingBanner"] {
		duration := min(c.seconds, c.input("baseBannerDuration")+c.base("BannerLingerSeconds"))
		value := c.apply("BannerAuraMagnitude", c.input("baseBannerMagnitude"))
		s["MeanBannerBonus"] = value * duration / c.seconds
		s["MeanAllyBannerBonus"] = 0
		if !c.has("SelfAura") {
			s["MeanAllyBannerBonus"] = value * min(c.seconds, c.input("baseBannerDuration")) / c.seconds
		}
	}
	if c.m.Config["initialGlory"].Value != "" || c.input("spentGlory") > 0 || s["GloryGenerated"]+s["BannerGloryReturned"] > 0 {
		spent := c.input("spentGlory") * (1 - c.chance("RetainGloryChance"))
		s["GloryBalance"] = max(0, c.input("initialGlory")+s["GloryGenerated"]+s["BannerGloryReturned"]-spent)
	}
	if c.input("baseCurseDuration") > 0 {
		delay := curseDelay(c.mods, c.input("baseCurseDelay"))
		duration := min(max(0, c.seconds-delay), max(c.input("baseCurseDuration"), s["CurseActiveSeconds"]))
		s["MeanCurseMagnitude"] = duration * c.apply("CurseEffect", c.input("baseCurseMagnitude")) / c.seconds
	}
}

func (c clientScenario) summonSeries() {
	s := c.s
	if c.input("initialTotemLife") > 0 {
		if _, ok := s["TotemLifeAfterHit"]; !ok {
			s["TotemLifeAfterHit"] = max(0, c.input("initialTotemLife")-c.input("minionHitSize"))
		}
		speed := max(c.input("baseTotemSpeed"), s["TotemActionSpeedPct"])
		count := min(c.input("summonedTotems"), max(c.input("baseTotemLimit"), s["MaximumTotems"]))
		s["TotemAttackCapacity"] = count * speed / 100 * c.seconds * c.input("minionHitsRate")
		s["TotemStunTotal"] = s["TotemAttackCapacity"] * max(c.input("stunGain"), s["TotemStunPerHit"])
	}
	if c.input("baseCompanionDamage") > 0 {
		s["CompanionSeriesDamage"] = max(s["CompanionAttackHit"], c.input("baseCompanionDamage")) * c.input("minionHitsRate") * c.seconds * (1 + .2*s["CompanionOnslaughtProbability"])
	}
	if c.input("minionLifeBase") == 0 || c.input("minionHitSize") == 0 || c.input("incomingInterval") < .1 {
		return
	}
	for _, kind := range []string{"Physical", "Cold", "Lightning", "Fire"} {
		c.minionWindow(kind, c.minionHit(kind))
	}
}
func (g *damageGroup) limitMinionLife(m build.Model) {
	if configured(m, "minionLifeBase", 0) <= 0 || configured(m, "minionHitSize", 0) <= 0 || configured(m, "incomingInterval", 0) < .1 {
		return
	}
	for _, kind := range []string{"Physical", "Cold", "Lightning", "Fire"} {
		if m.Config["minionTakes"+kind].Value != "true" {
			continue
		}
		c := clientScenario{m: m, s: map[string]float64{}, mods: g.damage.Mods, seconds: min(120, g.damage.Stats["MinionLifetime"])}
		c.summons()
		c.minionWindow(kind, c.minionHit(kind))
		g.damage.Stats["MinionLifetime"] = c.s["Minion"+kind+"ActiveSeconds"]
		return
	}
}

func (c clientScenario) minionHit(kind string) float64 {
	hit := c.input("minionHitSize")
	if kind == "Physical" {
		hit *= 1 - min(.9, c.chance("MinionPhysicalReduction"))
	} else {
		key := "Minion" + kind + "Resist"
		resist := min(90, 75+c.base(key+"Max"), configured(c.m, "minionBaseResist", 0)+c.base(key))
		hit *= 1 - resist/100
	}
	return hit
}

// Четыре независимые серии. Урон разных типов не суммируется. Восстановление
// от попадания распределено по времени и прекращается со смертью приспешника.
func (c clientScenario) minionWindow(kind string, hit float64) {
	s := c.s
	interval := c.input("incomingInterval")
	maximum := c.apply("MinionLife", c.input("minionLifeBase"))
	life, shield := maximum, s["MinionShield"]
	duration := c.seconds
	recoup := rules.Number("recoup_duration", 0)
	for i := 1; float64(i)*interval <= c.seconds && i <= 1200; i++ {
		at := float64(i) * interval
		absorbed := min(shield, hit)
		shield -= absorbed
		life -= hit - absorbed
		if life <= 0 {
			duration = min(c.seconds, at+c.base("MinionDeathDelay"))
			break
		}
		dt := min(interval, c.seconds-at)
		restored := s["MinionLifePerSecond"] * dt
		if recoup > 0 && c.has("MinionRecoup") {
			for j := 0; j < i && float64(j)*interval < recoup; j++ {
				restored += hit * c.chance("MinionRecoup") * min(dt, recoup-float64(j)*interval) / recoup
			}
		}
		life = min(maximum, life+restored)
	}
	prefix := "Minion" + kind
	s[prefix+"ActiveSeconds"] = duration
	s[prefix+"LifeLeft"] = max(0, life)
	s[prefix+"Hits"] = duration * c.input("minionHitsRate")
	cooldown := configured(c.m, "minionCooldownSeconds", 0)
	if v, ok := s["MinionCooldownSeconds"]; ok {
		cooldown = v
	}
	if cooldown > 0 {
		s[prefix+"SpecialUses"] = math.Ceil(duration / cooldown)
	}
}

// Потеря здоровья от осквернённой крови ограничена как самой кровью,
// так и фактическим уроном попаданий. Периодический урон её не расходует.
func (c clientScenario) bloodAndRetaliation() {
	s := c.s
	if s["BloodFeverLifePerSecond"] > 0 {
		available := s["BloodFeverLifePerSecond"] * c.seconds
		loss := min(available, max(0, s["FullHitDPS"]*c.seconds-s["MaliceLifeLoss"]))
		s["CorruptedBloodLossPerSecond"] = (loss + s["MaliceLifeLoss"]) / c.seconds
		s["TargetCorruptedBloodLeft"] = min(c.input("enemyMaxLife")/2, s["TargetCorruptedBloodLeft"]+available-loss)
	}
	if c.flags["incomingMelee"] && s["ThornsHit"] > 0 {
		n := configured(c.m, "incomingHits", s["SharedDefence"]*s["DefenceHits"])
		s["RetaliationDPS"] = s["ThornsHit"] * n / c.seconds
		s["RetaliationLeechGenerated"] = s["ThornsLifeLeech"] * n
	}
}

func (c clientScenario) nearbyExplosions(n float64) {
	if n <= 0 {
		return
	}
	s := c.s
	if s["ChayulaExplosions"] > 0 {
		s["NearbyChaosExplosionDamage"] = s["ChayulaExplosionDamage"]
	}
	total := s["NearbyFireExplosionDamage"] + s["NearbyPhysicalExplosionDamage"] + s["NearbyChaosExplosionDamage"]
	if total > 0 {
		s["NearbyRawExplosionDPS"] = total * n / c.seconds
	}
}
