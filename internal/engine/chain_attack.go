package engine

import (
	"fmt"
	"math"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Правило выбирается по паре идентификаторов клиента. Изменение состава
// цепочки при обновлении лиги требует повторной проверки порядка действий.
type sequenceRule struct {
	child, weapon, kind string
}

var attackSequences = map[string]sequenceRule{
	"BladePlungePlayer":                  {"TriggeredBladePillarPlayer", "two_hand_sword", "plunge"},
	"WolfLunarBlessingPlayer":            {"WolfLunarBlessingBeamAttackPlayer", "talisman", "moon"},
	"WolfPouncePlayer":                   {"SupportWolfPouncePlayer", "talisman", "pounce"},
	"AncestralCryPlayer":                 {"AncestralCryShockwavePlayer", "", "ancestral"},
	"IceTippedArrowsPlayer":              {"IceTippedArrowsIceFragmentPlayer", "", "arrows"},
	"BloodstalkerPlayer":                 {"BloodstalkerProjectilePlayer", "", "prey"},
	"CulturalBannerMarakethPlayer":       {"CulturalBannerMarakethWhirlwindPlayer", "", "wind"},
	"CulturalBannerKaruiPlayer":          {"CulturalBannerKaruiStonePlayer", "", "stoneBurst"},
	"NightmarePlayer":                    {"NightmareStrikePlayer", "", "nightmare"},
	"DuplicityPlayer":                    {"EngulfedInDarknessPlayer", "", "counter"},
	"WolfShredPlayer":                    {"IceFragmentsPlayer", "talisman", "wolf"},
	"GravenStakesAmmoPlayer":             {"GravenStakesPlayer", "crossbow", "stakes"},
	"ChargedStaffPlayer":                 {"ChargedStaffShockwavePlayer", "staff", "staff"},
	"SlicingWindsPlayer":                 {"SlicingWindsShockwavePlayer", "sword", "winds"},
	"ShockAndAwePlayer":                  {"ChargedArcBoltsPlayer", "", "shock"},
	"InfernalCryPlayer":                  {"InfernalCryCorpseExplosionPlayer", "", "infernal"},
	"IntimidatePlayer":                   {"TriggeredIntimidateShockwavePlayer", "", "intimidate"},
	"FortifyingCryPlayer":                {"FortifyingCryShockwavePlayer", "", "fortify"},
	"ShockwaveTotemPlayer":               {"ShockwaveTotemQuakePlayer", "mace", "totem"},
	"SiegeBallistaPlayer":                {"SiegeBallistaProjectilePlayer", "crossbow", "totem"},
	"ArtilleryBallistaPlayer":            {"ArtilleryBallistaProjectilePlayer", "crossbow", "totem"},
	"SiegeOfSandsPlayer":                 {"CloneSiegeOfSandsDashPlayer", "sword", "sand"},
	"SiegeOfTimePlayer":                  {"CloneSiegeOfTimeDashPlayer", "sword", "sand"},
	"StormhuntPlayer":                    {"StormshroudPlayer", "spear", "storm"},
	"FragmentsOfThePastPlayer":           {"FragmentsOfThePastFragmentPlayer", "", "volcano"},
	"AscendancyFragmentsOfThePastPlayer": {"AscendancyFragmentsOfThePastFragmentPlayer", "", "volcano"},
	"VoltaicBarrierPlayer":               {"VoltaicBarrierTriggeredChainLightningPlayer", "", "wall"},
	"ShadowIllusionPlayer":               {"ShadowIllusionSpawnPlayer", "", "shade"},
	"VoidIllusionPlayer":                 {"VoidIllusionSpawnPlayer", "", "shade"},
	"TrailOfCaltropsPlayer":              {"TriggeredTrailOfCaltropsPlayer", "", "caltrops"},
	"RainOfBladesPlayer":                 {"RainOfBladesTriggeredPlayer", "", "blades"},
}

func attackSequence(g build.Gem) (sequence, sequenceRule, bool) {
	q, ok := sequenceOf(g)
	rule, found := attackSequences[q.Root.ID]
	if !ok || !found || q.Linked[0].ID != rule.child || !q.validParts(rule.kind) {
		return sequence{}, rule, false
	}
	return q, rule, true
}

func (q sequence) validParts(kind string) bool {
	switch kind {
	case "pounce":
		return len(q.Linked) == 3 && q.Linked[1].ID == "WolfPounceMarkPlayer" && q.Linked[2].ID == "WolfPounceSummonWolfPlayer" && q.Root.Parts[0].Damage[q.level] > 0
	case "plunge":
		if len(q.Root.Parts) != 5 || len(q.Linked[0].Parts) < 2 || q.root("base_maximum_channel_time_ms") <= 0 {
			return false
		}
		for _, part := range q.Root.Parts {
			if part.Damage[q.level] <= 0 {
				return false
			}
		}
	}
	return true
}

func (rule sequenceRule) allowedWeapon(w equipment) bool {
	if w.unverified || w.weapon == nil || w.weapon.Speed <= 0 {
		return false
	}
	if rule.kind == "arrows" {
		return w.matchesWeapon("bow") || w.matchesWeapon("spear")
	}
	return rule.weapon == "" || w.matchesWeapon(rule.weapon)
}

func (c *Calculator) prepareSequence(m build.Model, r *calculation.Result, g build.Gem, source string) bool {
	q, rule, ok := attackSequence(g)
	if !ok {
		return prepareReaction(r, g, source)
	}
	q.describe(r)
	q.describeReaction(r, source, rule.kind)
	w := c.held(m, "Weapon 1")
	if !rule.allowedWeapon(w) {
		warn(r, source, "Для цепочки атак требуется подходящее оружие активного набора.")
		return true
	}
	if rule.kind == "fortify" && !q.shield(r, c.held(m, "Weapon 2"), source) {
		return true
	}
	if c.held(m, "Weapon 2").weapon != nil {
		warn(r, source, "Для связанных атак с двумя оружиями рассчитана только правая рука.")
	}
	s := r.Stats
	s["WeaponPhysicalMin"], s["WeaponPhysicalMax"], s["WeaponSpeed"] = w.weapon.Min, w.weapon.Max, w.weapon.Speed
	addCritical(r, w.weapon.Crit, source)
	s["ChainAttack"] = 1
	if rule.kind == "storm" || rule.kind == "plunge" {
		channelStats(m, r, g, q.Root)
	}
	if cooldown := q.Root.Cooldown[q.level]; cooldown[1] > 0 {
		s["BaseCooldown"] = float64(cooldown[1]) / 1000
	}
	q.options(m, r, source, rule.kind)
	return true
}

func (q sequence) options(m build.Model, r *calculation.Result, source, kind string) {
	s := r.Stats
	switch kind {
	case "moon":
		r.Modifiers.Add("UsesRage", modifier.Base, 1, source)
		assumption(r, source+".moon", "Благословение действует на героя, волков и волколаков. По одной цели попадает первый луч, число пересекающихся лучей можно изменить в условиях боя.")
	case "wolf":
		assumption(r, source+".wolf", "Два первых взмаха, три быстрых и двойной завершающий удар. Осколки появляются при попадании по уже замороженной цели.")
	case "stakes":
		s["BoltCount"] = q.root("base_number_of_crossbow_bolts")
		s["NoManualReload"] = 1
		s["InitialStakes"] = max(0, configured(m, "initialStakes", 0))
		assumption(r, source+".stakes", "Начальный запас кольев задаётся в условиях. Ручная перезарядка запрещена. Цель остаётся в области взрыва, число проколов проверяется при детонации.")
		checkStakeStock(m, r)
	case "storm":
		s["PerfectWindowMS"] = q.root("perfect_strike_timing_window_base_ms")
		if m.Config["perfectTiming"].Value == "true" {
			s["PerfectRelease"] = 1
			delete(s, "BaseCooldown")
		}
		assumption(r, source+".storm", "Идеальный момент задан в условиях. Цель остаётся в буре. После попадания учитывается запрет повторного попадания по той же цели.")
	case "sand":
		s["SandStages"] = q.stages(m)
		s["TimeInfusedSand"] = max(0, configured(m, "timeInfusedSand", 0))
		assumption(r, source+".sand", "По умолчанию набираются все стадии. Цель находится на пути каждого рывка. Перемещения миражей считаются одновременными.")
	case "volcano":
		assumption(r, source+".ice", "Вулкан обновляется после окончания действия. В каждой волне по одной цели взрывается один осколок, если в условиях не указано больше.")
	case "totem":
		assumption(r, source+".totem", "Один тотем действует до окончания времени жизни. Для баллисты считается один попавший болт за залп, если в условиях не указано больше.")
	case "wall":
		assumption(r, source+".wall", "Цель остаётся между пилонами. Для запуска луча укажите прохождение снарядов через стену.")
	case "blades":
		assumption(r, source+".blades", "Клинок вызывается при попадании снарядом атаки во время усиления. Для каждого вызова нужен запас рунической защиты.")
	}
}

func finishSequence(m build.Model, r *calculation.Result) {
	s := r.Stats
	if s["ChainAttack"] == 0 {
		return
	}
	q, rule, _ := attackSequence(primaryGem(m))
	q.level = int(s["ChainLevel"])
	base := q.Root.Timing(q.level)
	s["WardCost"] += base.Cost["Ward"]
	if s["KalguurFreeGroup"] == float64(m.MainGroup) {
		s["WardCost"] = math.Floor(s["WardCost"] * s["WardCostFactor"])
	}
	if s["WardCost"] > s["MaxRunicWard"] {
		warn(r, "rotation.ward", fmt.Sprintf("Для применения нужно %.0f рунической защиты, доступно %.0f.", s["WardCost"], s["MaxRunicWard"]))
		return
	}
	period := q.period(r, rule.kind, base)
	if period <= 0 || math.IsInf(period, 0) {
		warn(r, "rotation.sequence", "Не определено время действия этого уровня.")
		return
	}
	s["Speed"] = 1 / period
	if rule.kind == "stakes" {
		s["Speed"] = boltRate(r, 1/period)
	}
	s["SequenceReady"] = 1
}

func (q sequence) attackPeriod(r *calculation.Result, a clientmeta.Action) float64 {
	t := a.Timing(q.level)
	base := t.Base
	if base <= 0 {
		base = 1 / r.Stats["WeaponSpeed"]
	}
	rate := r.Modifiers.Resolve("Speed", childScope(a, "physical")).Apply(1, modifier.Exact)
	if rate <= 0 || t.Speed <= -100 {
		return 0
	}
	return (base + t.Added) / (rate * (1 + t.Speed/100))
}

func (q sequence) period(r *calculation.Result, kind string, t clientmeta.ActionTime) float64 {
	s := r.Stats
	switch kind {
	case "shade", "caltrops":
		return 1
	case "totem":
		s["TotemAttackSeconds"] = q.attackPeriod(r, q.Linked[0])
		if s["TotemAttackSeconds"] <= 0 {
			return 0
		}
		return t.Cast
	case "moon", "arrows", "ancestral", "prey", "nightmare", "counter", "blades", "staff", "winds", "shock", "infernal", "intimidate", "fortify":
		return t.Cast
	}
	period := q.attackPeriod(r, q.Root)
	if period <= 0 {
		return 0
	}
	switch kind {
	case "sand":
		start := period * q.root("channel_start_duration_as_%_of_use_time") / 100
		end := period * q.root("channel_end_duration_as_%_of_use_time") / 100
		return start + s["SandStages"]*q.root("sandstorm_waltz_stage_gain_delay_ms")/1000 + end/(1+s["SandStages"]*q.root("sandstorm_waltz_attack_speed_+%_final_per_stage")/100)
	case "plunge":
		return q.plungePeriod(r, period, t)
	case "storm":
		s["AttackSeconds"] = 1 / s["WeaponSpeed"]
		s["ChannelBaseManaPerMinute"] = t.Cost["ManaPerMinute"]
		s["ChannelEndSeconds"] = period * q.root("channel_end_duration_as_%_of_use_time") / 100
		return 1 / finishChannelCost(r, 1/period)
	}
	return period
}
