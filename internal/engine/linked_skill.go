package engine

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

var linkedPercent = regexp.MustCompile("^([0-9]+)% (of Lightning Damage Converted to Cold Damage|increased Freeze Buildup)$")

func addLinkedItem(mods *modifier.List, line, source string) bool {
	if line == "Skills which Throw Traps have +1 Cooldown Uses" || line == "Skills which Throw Traps have +1 Cooldown Use" {
		mods.Add("TrapUses", modifier.Base, 1, source)
		return true
	}
	if x := linkedPercent.FindStringSubmatch(line); x != nil {
		value, _ := strconv.ParseFloat(x[1], 64)
		if x[2] == "increased Freeze Buildup" {
			mods.Add("FreezeBuildup", modifier.Increase, value, source)
		} else {
			mods.Add("LightningToCold", modifier.Base, value, source)
		}
		return true
	}
	if line == "Hits treat Frozen Enemy Monster Elemental Resistance values as inverted" {
		mods.Add("InvertFrozen", modifier.Base, 1, source)
		return true
	}
	return false
}

func (c *Calculator) fireBonus(gems []build.Gem) float64 {
	used := map[string]bool{}
	for _, g := range gems[1:] {
		if !g.Enabled {
			continue
		}
		rule, reason := c.supportRule(gems, g.ID, used)
		if reason != "" || rule.Costs[g.Level] <= 0 {
			continue
		}
		used[c.family(g.ID)] = true
		a := clientmeta.Actions(g.ID)
		if len(a) == 1 && len(a[0].Root.Parts) == 1 {
			if n := a[0].Root.Parts[0].Stats["supported_fire_skill_gem_level_+"]; n > 0 {
				return n
			}
		}
	}
	return 0
}

func (c *Calculator) linkedSkill(m build.Model, r *calculation.Result) {
	gem := primaryGem(m)
	root, hit, ok := clientmeta.LinkedAttack(gem.ID)
	if !ok || !gem.Enabled || !m.Groups[m.MainGroup-1].Enabled {
		return
	}
	source := gemSource(m.MainGroup, 1, gem)
	w := c.held(m, "Weapon 1")
	if !validTrapWeapon(w, root.ID, r, source) {
		return
	}
	gem = c.linkedLevel(gem, root, m.Groups[m.MainGroup-1].Gems, r)
	s := r.Stats
	cooldown := root.Cooldown[gem.Level]
	if hit.Parts[0].Damage[gem.Level] <= 0 || cooldown[0] <= 0 || cooldown[1] <= 0 {
		warn(r, source, "Для этого уровня нет полной шкалы срабатывания или перезарядки.")
		return
	}
	s["LinkedLevel"] = float64(gem.Level)
	s["WeaponPhysicalMin"], s["WeaponPhysicalMax"], s["WeaponSpeed"] = w.weapon.Min, w.weapon.Max, w.weapon.Speed
	addCritical(r, w.weapon.Crit, source)
	addSkillCosts(r, gem, source)
	c.addSupports(m, r, m.MainGroup, m.Groups[m.MainGroup-1].Gems)
	s["StoredUses"] = float64(cooldown[0]) + s["TrapThrow"]*(r.Modifiers.Resolve("TrapUses", nil).Base+r.Modifiers.Resolve("ExtraCooldownUses", nil).Base)
	if s["StoredUses"] <= 0 {
		s["StoredUses"], s["LinkedLevel"] = 0, 0
		warn(r, source, "После поддержки у ловушки нет доступных применений. Увеличьте число применений или уберите поддержку.")
		return
	}

	s["AttackDamagePct"] = hit.Parts[0].Damage[gem.Level] / 100
	linkedAilments(r, source)
	addLinkedProperties(r, hit, gem, source)
	if root.ID == trapConduitAction {
		s["ConduitTargetDistance"] = max(0, configured(m, "enemyDistance", 0))
		s["ConduitSecondaryTargetCap"] = min(s["ConduitChains"], max(0, configured(m, "nearbyEnemies", 0)))
	}
	if s["TrapThrow"] > 0 {
		trapThrowStats(r, m, hit, source)
	}
	if s["GasSeconds"] > 0 {
		return
	}
	diagnostic(r, "calculated", source, fmt.Sprintf("Действие %s → %s, уровень %d. Коэффициент первого попадания %.2f%%.", root.ID, hit.ID, gem.Level, s["AttackDamagePct"]))
}

func validTrapWeapon(w equipment, action string, r *calculation.Result, source string) bool {
	if action == releaseToxinsAction && !toxinTrapBase(w.definition.ID) {
		warn(r, source, "«Высвобождение токсинов» дарует ловушка в кувшине или амфоре в активном наборе.")
		return false
	}
	if action == trapConduitAction && !conduitTrapBase(w.definition.ID) {
		warn(r, source, "«Проводник» дарует проводящая или электрическая ловушка в активном наборе.")
		return false
	}
	if w.unverified || w.weapon == nil || w.weapon.Speed <= 0 || !strings.Contains(w.definition.ID, "/Traps/") {
		warn(r, source, "В активном наборе требуется оружие типа «Ловушка».")
		return false
	}
	return true
}

func (c *Calculator) linkedLevel(gem build.Gem, root clientmeta.Action, gems []build.Gem, r *calculation.Result) build.Gem {
	s := r.Stats
	if root.Has("ThrowsTrap") {
		gem.Level += int(r.Modifiers.Resolve("TrapLevel", nil).Base)
		s["TrapThrow"] = 1
	} else {
		s["HazardTrigger"] = 1
	}
	if root.Has("Fire") {
		s["LinkedFireBonus"] = c.fireBonus(gems)
		gem.Level += int(s["LinkedFireBonus"])
	}
	return gem
}

func linkedAilments(r *calculation.Result, source string) {
	s := r.Stats
	if s["ElementalFocus"] > 0 {
		for _, key := range []string{"CannotIgnite", "CannotShock"} {
			r.Modifiers.Add(key, modifier.Base, 1, source)
		}
	}

	for _, key := range []string{"BlindEffect", "ChillDuration", "ChillMagnitude", "AilmentChance"} {
		if mod := r.Modifiers.Resolve(key, nil); mod.Known {
			s[key+"Pct"] = mod.Increased
		}
	}
	if s["ChillDurationPct"] > 0 || s["ChillMagnitudePct"] > 0 {
		assumption(r, source, "Показаны прибавки к охлаждению. Фактическое замедление и его длительность зависят от цели.")
	}

}

func trapThrowStats(r *calculation.Result, m build.Model, hit clientmeta.Action, source string) {
	s := r.Stats
	if !usesDetonate(m) && m.Config["trapStealth"].Value == "true" {
		assumption(r, source, "Первые три ловушки срабатывают при выходе из скрытности. Порядок определяется ротацией. Затраты на вход в скрытность и урон тьмы не рассчитаны.")
	}
	if !usesDetonate(m) && m.Config["trapDetonate"].Value == "true" {
		assumption(r, source, "Ловушки активирует детонатор извне. Учитывается усиление от пассивных умений, без отдельной оплаты и времени применения детонатора.")
	}
	s["TrapsPerThrow"] = 1 + r.Modifiers.Resolve("ExtraTraps", nil).Base
	if s["TrapsPerThrow"] > 1 && m.Config["trapsOnTarget"].Value == "" {
		assumption(r, source, "Из-за разброса по одной цели засчитана одна ловушка за бросок. Число попаданий можно уточнить в условиях боя.")
	}
	s["TrapDetonationTimePct"] = r.Modifiers.Resolve("TrapDetonationTime", nil).Increased
	s["TrapLimitBonus"] = r.Modifiers.Resolve("TrapLimitBonus", nil).Base
	s["TrapLimit"] = baseTrapLimit + s["TrapLimitBonus"]
	s["RearmChance"] = r.Modifiers.Resolve("Rearm", nil).Base
	area := r.Modifiers.Resolve("TrapArea", nil)
	if hit.Has("Area") {
		area.Increased += r.Modifiers.Resolve("AttackArea", nil).Increased
	}
	s["TrapAreaPct"] = 100 * (area.Apply(1, modifier.Exact) - 1)
}
func linkedPartName(id string) string {
	switch id {
	case "ConcussiveTrapFrozenExplosionPlayer":
		return "Взрыв по замороженной цели"
	case "ConcussiveTrapFireProjectilesPlayer":
		return "Взрыв по подожжённой цели"
	case "FreezingTrapSecondaryPlayer":
		return "Малый взрыв"
	default:
		return "Дополнительная часть"
	}
}

func addLinkedProperties(r *calculation.Result, a clientmeta.Action, g build.Gem, source string) {
	s := r.Stats
	part := a.Parts[0]
	if part.Has("never_freeze") {
		s["CannotFreeze"] = 1
	}
	if part.Has("never_ignite") {
		r.Modifiers.Add("CannotIgnite", modifier.Base, 1, source)
	}
	if part.Has("global_poison_on_hit") {
		s["AlwaysPoison"] = 1
	}
	for _, key := range []string{"base_skill_area_of_effect_+%", "freezing_trap_number_of_secondary_explosions"} {
		amount := a.Quality[key] * float64(g.Quality) / 1000
		if key == "base_skill_area_of_effect_+%" {
			r.Modifiers.Add("TrapArea", modifier.Increase, amount, source)
		} else if part.Stats["freezing_trap_secondary_explosion_interval_ms"] > 0 && part.Values[g.Level][key] > 0 {
			s["SecondaryCount"] = part.Values[g.Level][key] + math.Floor(amount)
		}
	}
	linkedEffects(r, a, g, source)
}
func linkedEffects(r *calculation.Result, a clientmeta.Action, g build.Gem, source string) {
	s, part := r.Stats, a.Parts[0]
	if a.ID == trapConduitAction {
		trapConduitStats(r, g, a, source)
		return
	}
	if a.ID == "NullTrapPlayer" {
		r.Modifiers.Add("GainChaos", modifier.Base, a.QualityBonus(g.Quality, "active_skill_base_all_damage_%_to_gain_as_chaos"), source)
		assumption(r, source, "Поглощение тьмой ослепляет цель. Взрыв требует убийства, обездвиживания или расхода эффекта. Для подбора осколка задайте время до него.")
		return
	}
	if a.ID == "ClusterTrapPlayer" && len(a.Parts) > 1 {
		b := a.Parts[1]
		s["SecondaryCount"] = b.Value(g.Level, "base_number_of_projectiles")
		s["ClusterFirst"] = b.Value(g.Level, "cluster_trap_bomblet_minimum_detonation_time_ms") / 1000
		s["ClusterLast"] = b.Value(g.Level, "base_skill_detonation_time") / 1000
		s["ClusterQuality"] = a.QualityBonus(g.Quality, "active_skill_impale_magnitude_+%_final")
		assumption(r, source, "Малые взрывы по одной цели распределены равномерно по интервалу клиента. Детонатор подрывает оставшиеся бомбы сразу.")
		return
	}
	if a.ID == "FireTrapPlayer" || hasTrapCloud(a.ID) {
		elementalTrap(r, a, g, source)
		return
	}
	if g.Quality > 0 && a.Quality["maim_effect_+%"] == 0 && a.Quality["active_skill_electrocutes_as_though_dealt_damage_+%_final"] == 0 && a.Quality["base_skill_area_of_effect_+%"] == 0 && a.Quality["freezing_trap_number_of_secondary_explosions"] == 0 {
		warnQuality(r, g, source)
	}
	r.Modifiers.Add("FreezeBuildup", modifier.More, part.Stats["active_skill_hit_damage_freeze_multiplier_+%_final"], source)
	switch a.ID {
	case "ConcussiveTrapPlayer":
		assumption(r, source, "Ледяной взрыв требует заморозки. По подожжённой цели учитывается один взрыв огненного снаряда. Попадания по соседним врагам не суммируются.")
	case "FreezingTrapPlayer":
		assumption(r, source, "Число малых взрывов по одной цели задаётся в условиях. На каждый извлечённый основным взрывом прокол принят один ледяной осколок с задержкой из данных клиента.")
	case "ElectrocutionTrapPlayer":
		r.Modifiers.Add("CannotShock", modifier.Base, 1, source)
		pct := part.Stats["active_skill_electrocutes_as_though_dealt_damage_+%_final"] + a.Quality["active_skill_electrocutes_as_though_dealt_damage_+%_final"]*float64(g.Quality)/1000
		s["ElectrocuteMultiplier"] = (1 + pct/100) * r.Modifiers.Resolve("ElectrocuteBuildup", nil).Apply(1, modifier.Exact)
		assumption(r, source, "Рассчитаны прямой удар и электризация. Дополнительный урон наэлектризованного прокола не включён.")
	case "ShrapnelTrapPlayer":
		assumption(r, source, "Проколы хранят физический урон до защиты цели. Очерёдность наложения и извлечения рассчитана для попаданий, урон усреднён по меткости.")
	case "ReleaseDartsPlayer":
		assumption(r, source, "По одной цели попадает один из четырёх дротиков. Увечье действует на последующие атаки, яд учитывается при извлечении проколов.")
	default:
		warn(r, source, "Оценён первый удар ловушки. Специальные эффекты и вторичные поражения этой ловушки пока не учтены.")
	}
}

func finishLinked(r *calculation.Result, e native.Encounter, m build.Model) {
	s := r.Stats
	if s["LinkedLevel"] == 0 || s["Cooldown"] <= 0 {
		return
	}
	scope := modifier.Scope{"attack": true, "hit": true, "trap": s["TrapThrow"] > 0}
	s["CritChance"], s["CritBonus"] = native.CriticalStats(r.Modifiers, scope)
	s["HitChance"] = e.AttackChance(s, r.Modifiers)
	prepareMaim(r, e, m)
	s["Speed"] = s["WeaponSpeed"] * r.Modifiers.Resolve("Speed", scope).Apply(1, modifier.Exact)
	s["UsesPerSecond"] = min(s["Speed"], 1/s["Cooldown"])
	if s["HazardTrigger"] > 0 {
		s["UsesPerSecond"] = 0
	}
	if pct := r.Modifiers.Resolve("LifeOnKillPct", nil).Base; pct > 0 {
		s["LifeOnKill"] = math.Floor(s["Life"] * pct / 100)
		assumption(r, "rotation.kills", "Восстановление за убийство применяется при заданной частоте убийств других врагов.")
	}
	if area := r.Modifiers.Resolve("DetonatorArea", nil); area.Known {
		s["DetonatorAreaPct"] = area.Increased
	}
	s["FreezeMultiplier"] = r.Modifiers.Resolve("FreezeBuildup", nil).Apply(1, modifier.Exact)
}
