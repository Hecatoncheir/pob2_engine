package engine

import (
	"math"
	"slices"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

const (
	stormfire = "SupportStormfirePlayer"
	tempo     = "SupportUnsteadyTempoPlayer"
	beheadOne = "SupportBeheadPlayer"
	behead    = "SupportBeheadPlayerTwo"
	crystals  = "SupportHaemocrystalsPlayer"
	nova      = "SupportBloodNovaPlayer"
)

type hitEventState struct {
	phase                      int
	rareRate, rareFirst        float64
	expiry                     []float64
	remaining, aggravatedExtra float64
	bleeding                   bool
	shockEnd, shockTime        float64
}

func (v *gemTrigger) prepareCombat(m build.Model, r *calculation.Result, source string) {
	switch v.id {
	case tempo:
		warn(r, source, "Рассчитан цикл из трёх атак. В таблице нет величин замедления, усиления критического удара и урона.")
	case beheadOne, behead:
		v.rareRate = configured(m, "rareKillsPerSecond", 0)
		warn(r, source, "Учитываются срок и число похищенных свойств. Сами свойства убитых редких монстров неизвестны.")
		assumption(r, source, "Заданный темп убийств редких врагов отсчитывается от первого успешного попадания усиленным умением.")
	case crystals:
		v.bleeding = m.Config["enemyBleeding"].Value == "true"
		v.remaining = configured(m, "remainingBleedDamage", 0)
		assumption(r, source, "Кристаллы расходуют внешнее кровотечение один раз. Взрыв каждого попавшего фрагмента зависит от оставшегося урона кровотечения.")
		if v.bleeding && v.remaining == 0 {
			missing(r, "remainingBleedDamage", "Укажите оставшийся урон внешнего кровотечения для расчёта взрыва кристаллов.")
		}
	case nova:
		warn(r, source, "Рассчитаны срабатывание кровавого кольца и расход текущего здоровья. Урон кровавой лужи и попадания без подтверждённой базы не учтён.")
	case stormfire:
		assumption(r, source, "Бонус молнией к поджогу усредняется по времени шока от усиленного умения.")
	}
}

func (v *gemTrigger) startCombatHit(g *damageGroup, a clientmeta.Action, level int) bool {
	if len(a.Cooldown) == 1 && a.Cooldown[level][1] == 0 {
		level = 1
	}
	v.aggravatedExtra = v.value("haemocrystals_X_additional_crystals_on_consuming_aggravated_bleed")
	v.part, v.level = a.Parts[0], level
	v.hit = triggeredPart(g, a, level, "Physical", 1)
	if !v.hit.prepareCooldown(a, level) || a.Cooldown[level][1] <= 0 {
		return false
	}
	if v.id == crystals {
		v.hit.hit.damage.Mods.Add("CannotBleed", modifier.Base, 1, a.ID)
		g.children = append(g.children, v.hit)
	}
	return true
}

func (v *gemTrigger) payEvent(f *fight) {
	switch v.id {
	case tempo:
		key := [3]string{"TempoHobbleUses", "TempoCriticalUses", "TempoDamageUses"}
		f.gems.add(key[v.phase], 1)
		v.phase = (v.phase + 1) % 3
	}
}

func (v *gemTrigger) startStealing(f *fight, g *damageGroup) {
	if v.rareRate > 0 && v.rareFirst == 0 && g.damage.DamageOnHit() > 0 && v.credit.take(g.damage.ExpectedHits()) > 0 {
		v.rareFirst = f.now + 1/v.rareRate
	}
}

func (v *gemTrigger) recordShock(now, duration, seconds float64) {
	end := min(now+duration, seconds)
	v.shockTime += max(0, end-max(v.shockEnd, now))
	v.shockEnd = max(v.shockEnd, end)
}

func (g *damageGroup) stormfireDamage(ignite, seconds float64) float64 {
	if ignite <= 0 || seconds <= 0 {
		return 0
	}
	for _, v := range g.events {
		if v.id == stormfire {
			return ignite * v.value("support_stormfire_targets_shocked_by_this_take_%_of_damage_from_ignite_as_lightning_damage") / 100 * v.shockTime / seconds
		}
	}
	return 0
}

func (v *gemTrigger) stealCount(now float64) float64 {
	if v.rareFirst <= 0 || now+timeEpsilon < v.rareFirst {
		return 0
	}
	count, stat := 2., "support_executioner_gain_two_rare_monster_mod_on_kill_ms"
	if v.id == beheadOne {
		count, stat = 1, "support_executioner_gain_one_rare_monster_mod_on_kill_ms"
	}
	window := v.value(stat) / 1000
	total := 1 + math.Floor((now-v.rareFirst)*v.rareRate+timeEpsilon)
	expired := max(0, 1+math.Floor((now-window-v.rareFirst)*v.rareRate+timeEpsilon))
	return count * (total - expired)
}

func (f *fight) triggerBlood(v *gemTrigger, g *damageGroup) {
	if v.credit.take(g.damage.ExpectedHits()) < 1 {
		return
	}
	switch v.id {
	case nova:
		life := f.life.current + 1
		cost := v.novaCost(f.now, life, 1)
		if cost <= 0 {
			return
		}
		f.life.spend(cost)
		f.gems.add("BloodNovaLifeConsumed", cost)
		f.gems.add("BloodNovaTriggers", 1)
	case crystals:
		if !v.bleeding || !v.ready(f.now) {
			return
		}
		v.bleeding = false
		f.gems.add("HaemocrystalsBleedsConsumed", 1)
		v.fragments(f, g.damage.Target.Aggravated)
	}
}

func (v *gemTrigger) fragmentCount(now float64, aggravated bool) int {
	v.expiry = slices.DeleteFunc(v.expiry, func(end float64) bool { return end <= now+timeEpsilon })
	n := int(v.value("base_number_of_projectiles"))
	if aggravated {
		n += int(v.aggravatedExtra)
	}
	return min(n, max(0, int(v.value("active_skill_global_maximum_fragments_limit"))-len(v.expiry)))
}

func (v *gemTrigger) fragments(f *fight, aggravated bool) {
	n := v.fragmentCount(f.now, aggravated)
	f.gems.add("HaemocrystalsCreated", float64(n))
	factor := v.remaining * v.value("support_haemocrystals_physical_damage_equal_to_%_of_remaining_bleed_damage") / 100
	at := f.now + v.value("base_skill_detonation_time")/1000
	v.hit.casts++
	for range n {
		v.expiry = append(v.expiry, at)
		if factor > 0 {
			f.queueAttack(scheduledAttack{hit: v.hit.hit, at: at, factor: factor})
		}
	}
}

func (v *gemTrigger) novaCost(now, life, reserve float64) float64 {
	cost := life * v.value("support_blood_nova_%_of_current_life_consumed") / 100
	if cost <= 0 || cost > life-reserve || !v.ready(now) {
		return 0
	}
	return cost
}
