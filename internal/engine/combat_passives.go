package engine

import (
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func combatPassives(m build.Model, r *calculation.Result, kind string, e native.Encounter) {
	mods := &r.Modifiers
	shiftBonuses(m, r)
	if e.Conditions["sprinting"] && mods.Resolve("SprintStunImmunity", nil).Known {
		r.Stats["CannotBeHeavyStunned"] = 1
	}
	attack := kind == "projectileAttack" || kind == "melee"
	projectile := kind == "projectileAttack" || kind == "projectileSpell"
	areaSpell := (kind == "spell" || kind == "projectileSpell") && mods.Resolve("AreaSpell", nil).Known
	for _, p := range []struct {
		from, to string
		active   bool
	}{
		{"SurgeArea", "SkillArea", mods.Resolve("ArcaneSurge", nil).Known},
		{"ElementalApplication", "FreezeBuildup", true},
		{"ElementalApplication", "ElectrocuteBuildup", true},
		{"FirstPoison", "PoisonMagnitude", true},
		{"AttackAilmentChance", "AilmentChance", attack},
		{"SurgeSpellDamage", "Damage.spell", mods.Resolve("ArcaneSurge", nil).Known},
		{"EmpoweredDamage", "Damage.attack", attack && e.Conditions["empoweredAttack"]},
		{"OpeningDamage", "Damage.hit", e.Conditions["openingBlow"]},
		{"OpeningCritBonus", "CritBonus", e.Conditions["openingBlow"]},
		{"DistantProjectile", "Damage.projectile", projectile && e.Distance > 6},
		{"ProjectileAilmentChance", "AilmentChance", projectile},
		{"AreaSpellDamage", "Damage.spell", areaSpell},
	} {
		if p.active {
			addPer(mods, p.from, p.to, 1)
		}
	}
	if projectile {
		projectileProximity(m, r, e.Distance)
	}
	if mods.Resolve("FirstPoison", nil).Known {
		assumption(r, "tree.firstPoison", "Бонус к яду рассчитан для исходного состояния цели. Смена состояния между наложениями яда не учитывается.")
	}
	mountainTeachings(m, r, attack)
	countPassives(m, r)
	connectedSupports(m, mods)
	if value := mods.Resolve("PhysicalAsRandomElement", nil).Base; value > 0 {
		for _, name := range []string{"Fire", "Cold", "Lightning"} {
			mods.Add("PhysicalAs"+name, modifier.Base, value/3, "tree.randomElement")
		}
		assumption(r, "tree.randomElement", "Для среднего получаемого урона перенос в случайную стихию разделён поровну между тремя стихиями.")
	}
	addPer(mods, "PhysicalPerTenRage", "Damage.physical", math.Floor(configured(m, "currentRage", 0)/10))
	addPer(mods, "MovementPerBlock", "MovementSpeed", configured(m, "blocksLastTen", 0))
	grenadePassives(r)
}

// Оба времени нужны для проверки соответствующего окна усиления.
// KeywordPopups клиента 27353744 задаёт 8 секунд для прилива колдовства.
func shiftBonuses(m build.Model, r *calculation.Result) {
	mods := &r.Modifiers
	step := mods.Resolve("SpellPerShiftSecond", nil).Increased
	need := mods.Resolve("SurgeAfterShift", nil).Base
	if step == 0 && need == 0 {
		return
	}
	if m.Config["shiftDuration"].Value == "" || m.Config["humanElapsed"].Value == "" {
		missing(r, "shiftDuration", "Укажите длительность смены облика и время после возврата в человеческий облик.")
		return
	}
	duration := configured(m, "shiftDuration", 0)
	elapsed := configured(m, "humanElapsed", 0)
	if step > 0 && elapsed < 8 {
		mods.Add("Damage.spell", modifier.Increase, min(80, step*math.Floor(duration)), "tree.shift")
	}
	if need > 0 && duration >= need && elapsed < 8 && !mods.Resolve("ArcaneSurge", nil).Known {
		*mods = append(*mods, modifier.Additional("You have Arcane Surge", "tree.shiftSurge")...)

	}
}

func connectedSupports(m build.Model, mods *modifier.List) {
	if m.MainGroup < 1 || m.MainGroup > len(m.Groups) || !mods.Resolve("DamagePerRed", nil).Known {
		return
	}
	group := m.Groups[m.MainGroup-1]
	if !group.Enabled || len(group.Gems) < 2 {
		return
	}
	counts := map[string]float64{}
	for _, g := range group.Gems[1:] {
		if colour, ok := clientmeta.SupportColour(g.ID); ok && g.Enabled {
			counts[colour]++
		}
	}
	addPer(mods, "DamagePerRed", "Damage", counts["Red"])
	addPer(mods, "SpeedPerGreen", "Speed", counts["Green"])
	addPer(mods, "CriticalPerBlue", "CritChance", counts["Blue"])
}

func projectileProximity(m build.Model, r *calculation.Result, distance float64) {
	near := r.Modifiers.Resolve("ProjectileNear", nil).Known
	if !near && !r.Modifiers.Resolve("ProjectileFar", nil).Known {
		return
	}
	if m.Config["enemyDistance"].Value == "" {
		missing(r, "enemyDistance", "Для специализации снарядов укажите расстояние до цели.")
		return
	}
	scale := min(1, max(0, (distance-3.5)/3.5))
	if near {
		scale = 1 - scale
	}
	r.Stats["ProximityHitMore"] = 20 * scale
	r.Modifiers.Add("Damage.hit", modifier.More, 20*scale, "tree.proximity")
}

func addPer(mods *modifier.List, from, to string, count float64) {
	if count <= 0 {
		return
	}
	if pct := mods.Resolve(from, nil).Increased; pct != 0 {
		mods.Add(to, modifier.Increase, count*pct, "tree."+from)
	}
}

func countPassives(m build.Model, r *calculation.Result) {
	mods := &r.Modifiers
	for _, p := range []struct{ config, from, to string }{
		{"stunCount", "ThresholdPerStun", "StunThreshold"},
		{"enemiesWithinTwo", "SpeedPerNear", "Speed.attack"},
		{"blindedInPresence", "PhysicalPerBlind", "Damage.physical"},
	} {
		addPer(mods, p.from, p.to, configured(m, p.config, 0))
	}
	count := 0.0
	for _, key := range []string{"enemyChilled", "enemyFrozen", "enemyShocked", "enemyIgnited", "enemyElectrocuted"} {
		if m.Config[key].Value == "true" {
			count++
		}
	}
	addPer(mods, "DamagePerElementalAilment", "Damage", count)
	if step := mods.Resolve("RageSpellStep", nil).Base; step > 0 {
		mods.Add("Damage.spell", modifier.More, math.Floor(configured(m, "currentRage", 0)/step), "tree.rage")
	}
}

func grenadePassives(r *calculation.Result) {
	s := r.Stats
	if s["GrenadeFuseSeconds"] <= 0 {
		return
	}
	delay := r.Modifiers.Resolve("GrenadeDelay", nil)
	delay.Increased += r.Modifiers.Resolve("GrenadeDetonationTime", nil).Increased
	s["GrenadeFuseSeconds"] = delay.Apply(s["GrenadeFuseSeconds"], modifier.Exact)
	s["ChildFuseSeconds"] = delay.Apply(s["ChildFuseSeconds"], modifier.Exact)
	if s["MiniFuseSeconds"] > 0 {
		s["MiniFuseSeconds"] = delay.Apply(s["MiniFuseSeconds"], modifier.Exact)
	}
	s["StoredUses"] += r.Modifiers.Resolve("ExtraCooldownUses", nil).Base + r.Modifiers.Resolve("GrenadeCooldownUses", nil).Base
	if r.Modifiers.Resolve("DoubleCooldownUses", nil).Known {
		s["StoredUses"] *= 2
	}
	if n := r.Modifiers.Resolve("GrenadeExtra", nil).Base; n > 0 {
		s["AdditionalGrenades"] = n
		assumption(r, "grenade.overlap", "Дополнительные гранаты учтены в числе снарядов. Число попаданий по одной цели задаётся отдельно.")
	}
}

func resourcePassives(m build.Model, r *calculation.Result) {
	s := r.Stats
	mods := &r.Modifiers
	mana := min(s["ManaUnreserved"], configured(m, "initialMana", s["ManaUnreserved"]))
	if boost := mods.Resolve("FullManaCastSpeed", nil).Increased; boost > 0 {
		s["FullManaCastSpeedPct"] = boost
		s["CastSpeedWithoutFullMana"] = mods.Resolve("Speed", modifier.Scope{"spell": true}).Increased
	}
	if mana > 0 && mana >= s["Mana"] {
		if s["FullManaCastSpeedPct"] > 0 {
			s["InitiallyFullMana"] = 1
		}
		addPer(mods, "FullManaCastSpeed", "Speed.spell", 1)
	}
	if mana > s["Mana"]*.35 {
		addPer(mods, "NotLowManaRegen", "ManaRegenRate", 1)
	} else {
		addPer(mods, "LowManaEfficiency", "ManaCostEfficiency", 1)
	}
	if es := s["EnergyShield"]; es > 0 && configured(m, "initialShield", es) <= es*.35 {
		boost := mods.Resolve("LowShieldRecharge", nil)
		if boost.Known {
			mods.Add("EnergyShieldRechargeRate", modifier.More, boost.Apply(100, modifier.Exact)-100, "tree.lowShield")
		}
	}
	stonefistEffects(m, r, mana)
	missingLifeRecovery(m, r)
}

func missingLifeRecovery(m build.Model, r *calculation.Result) {
	s, mods := r.Stats, &r.Modifiers
	if life := s["LifeUnreserved"]; life > 0 && mods.Resolve("RecoveryPerFive", nil).Known {
		initial := min(life, configured(m, "initialLife", life))
		addPer(mods, "RecoveryPerFive", "LifeRecovery", math.Floor(20*(life-initial)/life))
		assumption(r, "tree.missingLife", "Восстановление по недостающему здоровью определено для начала боя.")
	}
	for _, k := range []string{"NotLowManaRegen", "LowManaEfficiency", "LowShieldRecharge"} {
		if mods.Resolve(k, nil).Known {
			assumption(r, "tree.resourceState", "Бонусы за низкий запас маны и щита определены по началу боя. Переход через порог в течение ротации не симулируется.")
			break
		}
	}
}

func remnantGain(local, global modifier.List, amount float64) float64 {
	v := local.Resolve("RemnantEffect", nil)
	v.Increased += global.Resolve("RemnantEffect", nil).Increased
	return v.Apply(amount, modifier.Floor)
}

// Значения на одно событие не умножаем на произвольную частоту срабатывания.
func eventStats(r *calculation.Result) {
	s := r.Stats
	amount := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	for _, v := range []struct {
		key   string
		value float64
	}{
		{"LifeOnRevive", s["Life"] * s["LifeOnRevivePct"] / 100},
		{"LifePerStun", s["Life"] * s["LifePerStunPct"] / 100},
		{"ManaFlaskGuard", s["ManaFlaskAmount"] * amount("ManaFlaskGuardPct") / 100},
		{"FlaskGuard", s["LifeFlaskAmount"] * amount("FlaskGuardPct") / 100},
		{"BlockedGuard", (s["EstimatedHitTaken"] - s["EstimatedBlockedHitTaken"]) * amount("BlockedGuardPct") / 100},
	} {
		if v.value > 0 {
			s[v.key] = math.Floor(v.value)
		}
	}
	if s["SharedFlaskRecovery"] > 0 {
		s["LifeFlaskMana"] = s["LifeFlaskAmount"]
		s["ManaFlaskLife"] = s["ManaFlaskAmount"]
	}
	if s["CharmChargesPerSecond"] > 0 {
		s["CharmChargesPerSecond"] = r.Modifiers.Resolve("CharmCharges", nil).Apply(s["CharmChargesPerSecond"], modifier.Exact)
	}
	if s["SpellProjectilePairChance"] > 0 {
		s["ExpectedExtraSpellProjectiles"] = 2 * s["SpellProjectilePairChance"] / 100
	}
	if s["PresenceSlow"] > 0 {
		s["PresenceRadius"] = clientmeta.Hazards().Presence * math.Sqrt(max(0, 1+s["PresenceAreaPct"]/100))
	}
}

// Активность задаётся на момент действия, как для зарядов Попутного ветра.
// При обездвиживании 100% превосходящего шанса дают один урок за единицу силы.
func mountainTeachings(m build.Model, r *calculation.Result, attack bool) {
	limit := r.Modifiers.Resolve("TeachingLimit", nil).Base
	if limit <= 0 {
		return
	}
	n := configured(m, "mountainTeachings", 0)
	if configured(m, "lastTeachingSeconds", 0) >= r.Modifiers.Resolve("TeachingTimeout", nil).Base {
		n = 0
	}
	if m.Config["immobilisedEnemy"].Value == "true" {
		n += configured(m, "enemyPower", 1)
	}
	n = min(n, limit)
	s := r.Stats
	s["MountainTeachings"] = n
	assumption(r, "tree.mountain", "Число уроков горы фиксируется перед действием. Расход при следующем попадании или усиленной атаке показан отдельно.")
	if n <= 0 {
		return
	}
	s["TeachingsAfterHit"] = n - 1
	s["TeachingsAfterAttack"] = n
	r.Modifiers.Add("StunThreshold", modifier.More, 50, "tree.mountain")
	r.Modifiers.Add("MountainHitLimit", modifier.Base, 30, "tree.mountain")
	if attack {
		r.Modifiers.Add("Damage.attack", modifier.More, 15, "tree.mountain")
		s["TeachingsAfterAttack"] = n - 1
	}
}
