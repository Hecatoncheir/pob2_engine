package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func equipmentPassives(m build.Model, r *calculation.Result) {
	if slow := r.Modifiers.Resolve("EquipmentSlow", nil); slow.Known && !r.Modifiers.Resolve("ArmourMovementImmune", nil).Known {
		r.Modifiers.Add("MovementSpeed", modifier.More, slow.Apply(100, modifier.Exact)-100, "gear.movement")
	}
	mods := &r.Modifiers
	if n := mods.Resolve("EmptyCharmSpirit", nil).Base; n > 0 {
		count := max(0, min(3, mods.Resolve("CharmSlots", nil).Base)-mods.Resolve("EquippedCharms", nil).Base)
		r.Stats["EmptyCharmSlots"] = count
		mods.Add("SpiritBonus", modifier.Base, n*count, "tree.emptyCharms")
		r.Stats["SpiritBonus"] += n * count
	}
	augmentPassives(m, r)
	if mods.Resolve("SupportMajority", nil).Known || mods.Resolve("ColdPerBlue", nil).Known || mods.Resolve("HighestGemAttribute", nil).Known {
		supportColours(m, r)
	}
}

// Считаем вставленные камни, даже если группа отключена для DPS.
// В случае равенства максимума срабатывают все лидирующие цвета.
func supportColours(m build.Model, r *calculation.Result) {
	count := supportCounts(m)
	if r.Modifiers.Resolve("HighestGemAttribute", nil).Known {
		assumption(r, "tree.gemAttributes", "Требования камней можно покрывать наибольшей характеристикой. Для запаса по цветам принято обычное требование пяти единиц за поддержку, без исключений отдельных камней.")
	}
	if count[""] > 0 {
		assumption(r, "tree.supportColour", "Камни без однозначной характеристики исключены из подсчёта цветов.")
	}
	highest := max(count["Red"], count["Green"], count["Blue"])
	for _, row := range []struct {
		colour, element, stat string
		value                 float64
	}{
		{"Red", "Fire", "IncomingCritBonus", -100},
		{"Green", "Lightning", "MovingSkillPenalty", -40},
		{"Blue", "Cold", "SkillCost", -30},
	} {
		n := count[row.colour]
		r.Stats[row.colour+"Supports"] = n
		if r.Modifiers.Resolve("HighestGemAttribute", nil).Known {
			highestStat := max(r.Stats["Str"], r.Stats["Int"], r.Stats["Dex"])
			r.Stats[row.colour+"GemAttribute"] = highestStat
			r.Stats[row.colour+"SupportAttributeMargin"] = highestStat - 5*n
		}
		if step := r.Modifiers.Resolve(row.element+"Per"+row.colour, nil).Base; step > 0 {
			r.Modifiers.Add(row.element+"ResistMax", modifier.Base, math.Floor(n/step), "tree.supportColour")
		}
		if n > 0 && n == highest && r.Modifiers.Resolve("SupportMajority", nil).Known {
			r.Modifiers.Add(row.stat, modifier.More, row.value, "tree.supportMajority")
		}
	}
}

func supportCounts(m build.Model) map[string]float64 {
	count := map[string]float64{}
	for _, group := range m.Groups {
		for _, g := range group.Gems {
			if colour, ok := clientmeta.SupportColour(g.ID); ok {
				count[colour]++
			}
		}
	}
	return count
}

func sandsPhase(m build.Model, r *calculation.Result) {
	mods := &r.Modifiers
	if !mods.Resolve("SandsOfTime", nil).Known {
		return
	}
	if m.Config["sandsPhase"].Value == "" {
		missing(r, "sandsPhase", "Выберите фазу Песков времени от 0 до 20 секунд для расчёта скорости и площади.")
		return
	}
	phase := min(20, configured(m, "sandsPhase", 0))
	t := math.Abs(10-phase) / 10
	mods.Add("Speed", modifier.Increase, 1+59*t, "tree.sands")
	mods.Add("SkillArea", modifier.Increase, 60-59*t, "tree.sands")
	assumption(r, "tree.sands", "Для Песков времени выбрана фиксированная фаза двадцатисекундного цикла.")
}

func ascendancyEffects(m build.Model, r *calculation.Result, e native.Encounter) {
	s, mods := r.Stats, &r.Modifiers
	sandsPhase(m, r)
	if mods.Resolve("TailwindOnUse", nil).Known {
		n := min(10, configured(m, "tailwindStacks", 0))
		s["TailwindStacks"] = n
		mods.Add("Speed", modifier.Increase, 2*n, "tree.tailwind")
		mods.Add("MovementSpeed", modifier.Increase, n, "tree.tailwind")
		mods.Add("DeflectedPrevention", modifier.Base, n, "tree.tailwind")
		assumption(r, "tree.tailwind", "Число зарядов Попутного ветра фиксируется перед действием. Набор при применениях и сброс при попадании не симулируются.")
	}
	if e.Conditions["empoweredAttack"] && len(clientmeta.Attacks(primaryGem(m).ID)) > 0 {
		addPer(mods, "EmpoweredFreeze", "FreezeBuildup", 1)
	}
	if e.Conditions["minionCritRecently"] {
		addPer(mods, "RecentMinionSpeed", "MinionMovementSpeed", 1)
	}
	if e.Conditions["enemyCursedByYou"] {
		s["EnemyLifeRegenPct"] = mods.Resolve("CursedRegen", nil).Increased
		s["EnemyLifeReservedPct"] = mods.Resolve("CursedReserved", nil).Base
	}
	if mods.Resolve("CrushingBlows", nil).Known && m.Config["enemyPrimedForStun"].Value == "true" {
		s["HeavyStunOnHit"] = 1
	}
	concentration(m, r)
}

func concentration(m build.Model, r *calculation.Result) {
	s, mods := r.Stats, r.Modifiers
	maximum := mods.Resolve("ConcentrationLimit", nil).Base
	bonus := mods.Resolve("DamagePerMissingConcentration", nil).Base
	if maximum == 0 && bonus == 0 {
		return
	}
	pct := min(100, configured(m, "concentrationPct", 100))
	s["EnemyConcentrationPct"] = pct
	s["EnemyCooldownRecoveryFactor"] = .5 + .005*pct
	s["ConcentrationRegenDelay"] = mods.Resolve("ConcentrationDelay", nil).Base
	if s["EnemyLife"] > 0 {
		s["EnemyConcentration"] = s["EnemyLife"] * maximum / 100
		s["ConcentrationRegenPerSecond"] = s["EnemyConcentration"] * mods.Resolve("ConcentrationRegen", nil).Base / 100
	}
	r.Modifiers.Add("Damage", modifier.More, bonus*(1-pct/100), "tree.concentration")
	assumption(r, "tree.concentration", "Концентрация задана перед ударом. Скорость восстановления и потеря от попаданий показаны отдельно.")
}

// Подсказка CullingStrike клиента проверяет здоровье перед попаданием.
func cullThreshold(m build.Model) float64 {
	switch {
	case m.Config["enemyUnique"].Value == "true":
		return 5
	case m.Config["enemyRare"].Value == "true":
		return 10
	case opponentKind(m.Config["enemyProfile"].Value) == "magic":
		return 20
	}
	return 35
}

func effectiveCullThreshold(r *calculation.Result, threshold, support float64) float64 {
	v := r.Modifiers.Resolve("CullThreshold", nil)
	v.Increased += support
	return min(100, v.Apply(threshold, modifier.Exact))
}

func encounterEvents(m build.Model, r *calculation.Result) {
	s := r.Stats
	base := func(k string) float64 { return r.Modifiers.Resolve(k, nil).Base }
	if base("CullingStrike") > 0 {
		s["CullThresholdPct"] = effectiveCullThreshold(r, cullThreshold(m), 0)
		if configured(m, "enemyLifePct", 100) <= s["CullThresholdPct"] {
			s["CullOnNextHit"] = 1
		}
	}
	if base("IncomingUnlucky") > 0 {
		s["IncomingUnluckyPct"] = min(100, base("IncomingUnlucky"))
	}
	if base("RechargePerCombo") > 0 {
		s["RechargeDelayAfterCombo"] = max(0, s["EnergyShieldRechargeDelay"]-base("RechargePerCombo")*configured(m, "spentCombo", 0))
	}
	if base("WarcryCorpse") > 0 {
		s["WarcryCorpsePhysical"] = configured(m, "corpseLife", 0) * base("WarcryCorpse") / 100
	}
	killEffects(m, r)
}

func killEffects(m build.Model, r *calculation.Result) {
	s := r.Stats
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	if base("KillExplosionChance") > 0 {
		p := base("KillExplosionChance")
		if m.Config["enemyUndead"].Value == "true" || m.Config["enemyDemon"].Value == "true" {
			p *= 2
		}
		s["KillExplosionChance"] = p
		s["ExpectedPhysicalPerKill"] = s["EnemyLife"] * p / 100
	}
	if base("PhysicalCurseExplosion") > 0 && m.Config["enemyCursedByYou"].Value == "true" {
		s["ExpectedPhysicalPerKill"] = s["EnemyLife"] * base("PhysicalCurseExplosion") / 400
	}
	if base("CurseExplosionChance") > 0 && m.Config["enemyCursedByYou"].Value == "true" {
		s["ExpectedChaosPerKill"] = s["EnemyLife"] * base("CurseExplosionChance") / 400
	}
	if base("ReaperPerPower") > 0 && (m.Config["enemyUnique"].Value == "true" || m.Config["enemyRare"].Value == "true") {
		s["ReaperPerKill"] = base("ReaperPerPower") * configured(m, "enemyPower", 0)
	}
}

func targetLifeEffects(r *calculation.Result) {
	s := r.Stats
	if pct := s["EnemyLifeReservedPct"]; pct > 0 && s["EnemyLife"] > 0 {
		s["EnemyHitPool"] = s["EnemyEnergyShield"] + s["EnemyLife"]*(1-pct/100)
	}
	if s["EnemyConcentration"] > 0 && s["EffectiveHitDPS"] > 0 {
		s["ConcentrationLossPerSecond"] = s["EffectiveHitDPS"] * r.Modifiers.Resolve("ConcentrationDamage", nil).Base / 100
	}
	if pct := s["CullThresholdPct"]; pct > 0 && s["FullHitDPS"] > 0 && s["EnemyLife"] > 0 {
		pool := max(0, s["EnemyHitPool"]-s["EnemyLife"]*pct/100)
		s["EstimatedCullThresholdSeconds"] = pool / s["FullDPS"]
		diagnostic(r, "info", "target.cull", fmt.Sprintf("Добивание проверяется до удара при %.0f%% здоровья. Время достижения порога показано отдельно.", pct))
	}
}
