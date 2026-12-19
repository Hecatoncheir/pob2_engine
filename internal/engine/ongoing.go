package engine

import (
	"fmt"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

func effectDuration(effect clientmeta.Ongoing, level int) float64 {
	if ms, ok := effect.Durations[level]; ok {
		return ms
	}
	return effect.Duration
}

// Клиент задаёт постепенный урон за минуту. Его не умножаем на скорость
// применения или шанс критического удара и не складываем с DPS попадания.
func addOngoing(r *calculation.Result, skill build.Gem, source string) bool {
	effect := clientmeta.OngoingEffect(skill.ID)
	value, known := effect.Values[skill.Level]
	if !known || skill.StatSet > 1 {
		return false
	}
	r.Stats["BaseDuration"] = (effectDuration(effect, skill.Level) + r.Modifiers.Resolve("DurationMs", nil).Base) / 1000
	if effect.Kind == "zombie" {
		r.Stats["ZombieLimit"] = effect.Limit
		r.Stats["ChargedZombieHitBonus"] = value

		return true
	}
	dps := rules.Number("dot_per_second", value)
	r.Modifiers.Add("DotBase."+effect.Kind, modifier.Base, dps, source)
	r.Stats["BaseDotDPS"] = dps
	return true
}

func estimateOngoing(r *calculation.Result, skill build.Gem) {
	if _, ok := r.Stats["BaseDotDPS"]; !ok {
		return
	}
	effect := clientmeta.OngoingEffect(skill.ID)
	scope := modifier.Scope{"spell": true, "dot": true, effect.Kind: true}
	if element := projectileVortexElement(skill.ID); element != "" {
		scope = modifier.Scope{strings.ToLower(element): true, "elemental": element == "Fire", "dot": true, "area": true, "projectile": true}
	}
	if skill.ID == flameWallID {
		scope = modifier.Scope{"fire": true, "elemental": true, "dot": true, "area": true}
	}
	if duration := r.Stats["Duration"]; duration > 0 && duration <= 1 {
		if pct := r.Modifiers.Resolve("ShortDot", nil).Base; pct > 0 {
			r.Modifiers.Add("Damage.dot", modifier.More, pct, "support.shortDot")
		}
	}
	amount := r.Modifiers.Resolve("Damage", scope)
	r.Stats["DotDPS"] = max(0, amount.Apply(r.Stats["BaseDotDPS"], modifier.Exact))
}

func ongoingLines(id string, level int) []string {
	effect := clientmeta.OngoingEffect(id)
	value, ok := effect.Values[level]
	if !ok {
		return nil
	}
	lines := []string{fmt.Sprintf("Базовая длительность — %g с", effectDuration(effect, level)/1000)}
	if effect.Kind == "zombie" {
		return append(lines, fmt.Sprintf("Базовое число зомби — до %g", effect.Limit), fmt.Sprintf("Бонус урона попадания усиленного зомби — %g%%", value))
	}
	return append(lines, fmt.Sprintf("%s · базовый постепенный урон в секунду — %.2f", damageLabel(effect.Kind), value/60))
}
