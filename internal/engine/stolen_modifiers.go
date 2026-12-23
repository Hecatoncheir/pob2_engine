package engine

import (
	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

// KeywordPopups, LowLife. Когда заданы оба числа, сравниваем их
// до округления процентов. Иначе используем условие из редактора.
func targetOnLowLife(m build.Model) bool {
	maximum := configured(m, "enemyMaxLife", 0)
	if maximum > 0 && m.Config["enemyCurrentLife"].Value != "" {
		return configured(m, "enemyCurrentLife", maximum)*100 <= maximum*35
	}
	return m.Config["enemyLowLife"].Value == "true"
}

func (a supportAction) restrictEinhar() {
	if targetOnLowLife(a.m) {
		return
	}
	more("Damage")(a, -100)
	metric("EinharDamageBlocked")(a, 1)
}

// Число и время берём из параметра действия. У Ритуала Эйнара в
// 27615557 текст говорит об одном свойстве, числовое правило задаёт два.
func (v *gemTrigger) stolenLimits() (int, float64) {
	if v.id == beheadOne {
		return 1, v.value("support_executioner_gain_one_rare_monster_mod_on_kill_ms") / 1000
	}
	return 2, v.value("support_executioner_gain_two_rare_monster_mod_on_kill_ms") / 1000
}

func (v *gemTrigger) prepareTheft(m build.Model, r *calculation.Result, source string) {
	count, seconds := v.stolenLimits()
	r.Stats["BeheadDurationSeconds"] = seconds
	r.Stats["BeheadModifiersPerKill"] = float64(count)
	if v.id == einhar {
		assumption(r, source, "Ритуал Эйнара наносит урон только цели с малым количеством здоровья. Для похищения использованы два свойства на 300 с по числовому правилу GGG.")
		if !targetOnLowLife(m) {
			return
		}
	}
	v.rareRate = configured(m, "rareKillsPerSecond", 0)
	if v.rareRate <= 0 {
		assumption(r, source, "Без убийств редких врагов похищенных свойств нет. В условиях боя можно задать темп убийств и выбрать свойства.")
		return
	}
	assumption(r, source, "Отсчёт заданного темпа убийств редких врагов начинается с первого попадания усиленной атакой. Повторное получение того же свойства обновляет его срок.")
	selected := 0
	for i, name := range damageElements {
		if m.Config["stolen"+name].Value == "true" {
			v.stolen[i] = true
			selected++
		}
	}
	if selected != count {
		v.stolen = [5]bool{}
		warn(r, source, "Учитываются срок и число похищенных свойств. Выберите столько разных свойств урона, сколько даёт одно убийство. Остальные свойства редких монстров пока не рассчитаны.")
	}
}

// Mods.datc64, PlayerMonsterDamageGainedAs{Cold,Fire,Lightning,Chaos}1.
// В сборке 27615557 минимум и максимум всех четырёх модификаторов равны 40.
// Прибавки считаются от общей базы, без повторного усиления друг друга.
func (f *fight) applyStolen(gain *[5]float64) {
	var active [5]bool
	for _, v := range f.gems.thefts {
		if v.stealCount(f.now) == 0 {
			continue
		}
		for i, on := range v.stolen {
			active[i] = active[i] || on
		}
	}
	for i, on := range active {
		if on {
			gain[i] += 40
		}
	}
}

func (g *damageGroup) reportTheft(s map[string]float64, seconds float64) {
	for _, v := range g.events {
		switch v.id {
		case behead, beheadOne, einhar:
			s["BeheadActiveModifiers"] += v.stealCount(seconds)
		}
	}
}
