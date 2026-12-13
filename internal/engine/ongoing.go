package engine

import (
	"fmt"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Клиент задаёт постепенный урон за минуту. Его не умножаем на скорость
// применения или шанс критического удара и не складываем с DPS попадания.
func addOngoing(r *calculation.Result, skill build.Gem, source string) bool {
	effect := clientmeta.OngoingEffect(skill.ID)
	value, known := effect.Values[skill.Level]
	if !known || skill.StatSet > 1 {
		return false
	}
	r.Stats["BaseDuration"] = effect.Duration / 1000
	if effect.Kind == "zombie" {
		r.Stats["ZombieLimit"] = effect.Limit
		r.Stats["ChargedZombieHitBonus"] = value
		warn(r, source, "Показаны базовые параметры зомби. Урон и скорость атак приспешников пока не рассчитаны.")
		return true
	}
	r.Modifiers.Add("DotBase."+effect.Kind, modifier.Base, value/60, source)
	r.Stats["BaseDotDPS"] = value / 60
	warn(r, source, "Постепенный урон одного эффекта без защиты цели, распространения и дополнительных стихий.")
	return true
}

func estimateOngoing(r *calculation.Result, skill build.Gem) {
	if _, ok := r.Stats["BaseDotDPS"]; !ok {
		return
	}
	effect := clientmeta.OngoingEffect(skill.ID)
	scope := modifier.Scope{"spell": true, effect.Kind: true}
	amount := r.Modifiers.Resolve("Damage", scope)
	r.Stats["DotDPS"] = max(0, amount.Apply(r.Stats["BaseDotDPS"], modifier.Exact))
}

func ongoingLines(id string, level int) []string {
	effect := clientmeta.OngoingEffect(id)
	value, ok := effect.Values[level]
	if !ok {
		return nil
	}
	lines := []string{fmt.Sprintf("Базовая длительность — %g с", effect.Duration/1000)}
	if effect.Kind == "zombie" {
		return append(lines, fmt.Sprintf("Базовое число зомби — до %g", effect.Limit), fmt.Sprintf("Бонус урона попадания усиленного зомби — %g%%", value))
	}
	return append(lines, fmt.Sprintf("%s · базовый постепенный урон в секунду — %.2f", damageLabel(effect.Kind), value/60))
}
